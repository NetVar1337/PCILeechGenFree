package svgen

import (
	"fmt"
	"math/bits"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/sercanarga/pcileechgen/internal/firmware/barmodel"
)

const (
	// Below this many plain registers, flip-flops cost less than block RAM.
	blockStorageMinRegisters = 64

	blockPageBytes = 1024
	blockPageWords = blockPageBytes / 4
	ramb36Words    = 1024 // RAMB36 as 1K x 32
)

// BlockStorage places a BAR's plain registers in block RAM. Donor values and
// write masks are ROM, and host writes land in RAM. RAM cannot be cleared in one
// cycle, so resettable per-byte "written" flags choose between RAM and ROM.
type BlockStorage struct {
	Pages     []BlockPage // writable pages first, so only those need mask and RAM
	Registers []BlockRegister

	WritablePages     int
	WritableRegisters []barmodel.BARRegister

	offsets map[uint32]bool
}

// BlockPage maps one 1 KiB BAR page to a slot in the memories.
type BlockPage struct {
	Number uint32 // BAR offset / 1024
	Slot   int
}

// BlockRegister is a register's word index and contents.
type BlockRegister struct {
	barmodel.BARRegister
	Word int
}

func (b *BlockStorage) Words() int            { return len(b.Pages) * blockPageWords }
func (b *BlockStorage) WritableWords() int    { return b.WritablePages * blockPageWords }
func (b *BlockStorage) AddrBits() int         { return bits.Len(uint(b.Words() - 1)) }
func (b *BlockStorage) WritableAddrBits() int { return bits.Len(uint(b.WritableWords() - 1)) }

// SlotBits is at least 1 so the slot signal always has a legal width.
func (b *BlockStorage) SlotBits() int { return max(1, bits.Len(uint(len(b.Pages)-1))) }

// RAMB36 estimates the block RAMs used: donor values, plus masks and host writes.
func (b *BlockStorage) RAMB36() int {
	blocks := func(words int) int { return (words + ramb36Words - 1) / ramb36Words }
	return blocks(b.Words()) + 2*blocks(b.WritableWords())
}

// FlopRegisters returns the registers that stay in flip-flops.
func (c *SVGeneratorConfig) FlopRegisters() []barmodel.BARRegister {
	if c.BARModel == nil {
		return nil
	}
	if c.BlockStorage == nil {
		return c.BARModel.Registers
	}
	var regs []barmodel.BARRegister
	for _, reg := range c.BARModel.Registers {
		if !c.BlockStorage.offsets[reg.Offset] {
			regs = append(regs, reg)
		}
	}
	return regs
}

var templateRegisterPattern = regexp.MustCompile(`reg_0x([0-9A-Fa-f]{8})`)

// templateRegisters lists offsets the device templates access by name. Those
// must stay flip-flops. Reading them from the templates keeps the list current.
var templateRegisters = sync.OnceValues(func() (map[uint32]bool, error) {
	entries, err := templateFS.ReadDir("templates")
	if err != nil {
		return nil, err
	}
	offsets := make(map[uint32]bool)
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "bar_impl_device") {
			continue
		}
		data, err := templateFS.ReadFile(path.Join("templates", entry.Name()))
		if err != nil {
			return nil, err
		}
		for _, match := range templateRegisterPattern.FindAllStringSubmatch(string(data), -1) {
			offset, err := strconv.ParseUint(match[1], 16, 32)
			if err != nil {
				return nil, err
			}
			offsets[uint32(offset)] = true
		}
	}
	offsets[0x24] = true // HDA INTSTS reads are computed, not stored
	return offsets, nil
})

// planBlockStorage picks the registers that can live in block RAM, or returns
// nil when too few qualify.
func planBlockStorage(model *barmodel.BARModel, compiled *CompiledBehavior) (*BlockStorage, error) {
	if model == nil {
		return nil, nil
	}
	reserved, err := templateRegisters()
	if err != nil {
		return nil, fmt.Errorf("reading device template registers: %w", err)
	}
	ruleOwned := make(map[uint32]bool)
	if compiled != nil {
		for _, reg := range compiled.Registers {
			ruleOwned[reg.Offset] = true
		}
	}

	plan := &BlockStorage{offsets: make(map[uint32]bool)}
	var moved []barmodel.BARRegister
	writable := make(map[uint32]bool) // page number -> has writable registers
	for _, reg := range model.Registers {
		if reg.Width != 4 || reg.W1CMask != 0 || reg.IsRW1C || reg.IsFSMDriven ||
			reserved[reg.Offset] || ruleOwned[reg.Offset] || int64(reg.Offset) >= int64(model.Size) {
			continue
		}
		moved = append(moved, reg)
		plan.offsets[reg.Offset] = true
		page := reg.Offset / blockPageBytes
		writable[page] = writable[page] || reg.RWMask != 0
	}
	if len(moved) < blockStorageMinRegisters {
		return nil, nil
	}

	numbers := make([]uint32, 0, len(writable))
	for number, hasWritable := range writable {
		numbers = append(numbers, number)
		if hasWritable {
			plan.WritablePages++
		}
	}
	sort.Slice(numbers, func(i, j int) bool {
		if a, b := numbers[i], numbers[j]; writable[a] != writable[b] {
			return writable[a]
		}
		return numbers[i] < numbers[j]
	})
	slots := make(map[uint32]int, len(numbers))
	for slot, number := range numbers {
		slots[number] = slot
		plan.Pages = append(plan.Pages, BlockPage{Number: number, Slot: slot})
	}
	for _, reg := range moved {
		word := slots[reg.Offset/blockPageBytes]*blockPageWords + int(reg.Offset%blockPageBytes)/4
		plan.Registers = append(plan.Registers, BlockRegister{BARRegister: reg, Word: word})
		if reg.RWMask != 0 {
			plan.WritableRegisters = append(plan.WritableRegisters, reg)
		}
	}
	return plan, nil
}
