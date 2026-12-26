package donor

import (
	"encoding/binary"
	"fmt"
	"time"
)

// BARProbeResult is one 4-byte register's probe output.
type BARProbeResult struct {
	Offset    uint32 `json:"offset"`
	Original  uint32 `json:"original"`
	RWMask    uint32 `json:"rw_mask"`    // 1 = writable bit
	W1CMask   uint32 `json:"w1c_mask"`   // bits that self-cleared on write-of-1
	MaybeRW1C bool   `json:"maybe_rw1c"` // true if W1CMask != 0

	// Bits that differed between snapshots: self-changing or affected by reads.
	ChangedMask uint32 `json:"changed_mask,omitempty"`
}

// Capture methods recorded in BARProfile.Method.
const (
	ProfileMethodSnapshot   = "snapshot"    // values read, write behavior unknown
	ProfileMethodWriteProbe = "write_probe" // masks measured by write/readback
)

// MaxSnapshots bounds repeated reads of a donor BAR.
const MaxSnapshots = 32

const snapshotInterval = 100 * time.Millisecond

// BARProfile is the full probe output for one BAR.
type BARProfile struct {
	BarIndex  int              `json:"bar_index"`
	Size      int              `json:"size"`
	Method    string           `json:"method,omitempty"`    // empty in captures from older versions
	Snapshots int              `json:"snapshots,omitempty"` // completed reads when repeated snapshots were requested
	Probes    []BARProbeResult `json:"probes"`
}

// HasWriteEvidence reports whether any probe observed write behavior.
func (p *BARProfile) HasWriteEvidence() bool {
	if p == nil {
		return false
	}
	for _, probe := range p.Probes {
		if probe.RWMask != 0 || probe.W1CMask != 0 || probe.MaybeRW1C {
			return true
		}
	}
	return false
}

// AccessMeasured reports whether the masks are measurements, so that a zero mask
// means read-only rather than unknown. Older captures are judged by their masks.
func (p *BARProfile) AccessMeasured() bool {
	if p == nil {
		return false
	}
	if p.Method == "" {
		return p.HasWriteEvidence()
	}
	return p.Method == ProfileMethodWriteProbe
}

// ChangedRegisters counts registers that differed between snapshots.
func (p *BARProfile) ChangedRegisters() int {
	if p == nil {
		return 0
	}
	count := 0
	for _, probe := range p.Probes {
		if probe.ChangedMask != 0 {
			count++
		}
	}
	return count
}

func (p *BARProfile) validateMethod() error {
	if p == nil {
		return nil
	}
	switch p.Method {
	case "", ProfileMethodWriteProbe:
		return nil
	case ProfileMethodSnapshot:
		if p.HasWriteEvidence() {
			return fmt.Errorf("snapshot profile contains write masks")
		}
		return nil
	default:
		return fmt.Errorf("unknown profile method %q", p.Method)
	}
}

// BARProfiler reads BAR registers without writing by default.
type BARProfiler struct {
	active    bool
	snapshots int // read-only passes; values below 2 mean a single pass
}

func NewBARProfiler() *BARProfiler { return &BARProfiler{} }

// NewActiveBARProfiler enables write/readback probing.
func NewActiveBARProfiler() *BARProfiler { return &BARProfiler{active: true} }

// NewSnapshotBARProfiler reads each BAR several times to find changing registers.
func NewSnapshotBARProfiler(snapshots int) *BARProfiler {
	return &BARProfiler{snapshots: snapshots}
}

func snapshotRegisters(mem []byte, size int) []BARProbeResult {
	numRegs := size / 4
	probes := make([]BARProbeResult, 0, numRegs)
	for off := 0; off < numRegs*4; off += 4 {
		probes = append(probes, BARProbeResult{
			Offset:   uint32(off),
			Original: binary.LittleEndian.Uint32(mem[off : off+4]),
		})
	}
	return probes
}

// repeatSnapshots compares later reads with the first one and records the bits
// that changed. It returns the number of usable snapshots, including the first,
// and stops if the device disappears (every register reads 0xFFFFFFFF).
func repeatSnapshots(probes []BARProbeResult, total int, read func() []BARProbeResult) int {
	for done := 1; done < total; done++ {
		next := read()
		if len(next) != len(probes) || readsAllOnes(next) && !readsAllOnes(probes) {
			return done
		}
		for i := range probes {
			probes[i].ChangedMask |= probes[i].Original ^ next[i].Original
		}
	}
	return max(total, 1)
}

func readsAllOnes(probes []BARProbeResult) bool {
	for _, probe := range probes {
		if probe.Original != 0xFFFFFFFF {
			return false
		}
	}
	return true
}

// ProfileBARFromBuffer runs probing against an in-memory buffer (for tests).
func ProfileBARFromBuffer(buf []byte, barIndex int) *BARProfile {
	profile := &BARProfile{
		BarIndex: barIndex,
		Size:     len(buf),
		Method:   ProfileMethodWriteProbe,
	}
	profile.Probes = probeRegisters(buf, len(buf))
	return profile
}

// probeRegisters walks every DWORD in the region.
func probeRegisters(mem []byte, size int) []BARProbeResult {
	numRegs := size / 4
	probes := make([]BARProbeResult, 0, numRegs)

	for i := 0; i < numRegs; i++ {
		off := i * 4
		result := probeOneRegister(mem, uint32(off))
		probes = append(probes, result)
	}

	return probes
}

// classifyRegisterBits derives the RW mask and the W1C-suspect mask from probe
// readbacks. Split out from probeOneRegister so it can be tested without a device.
func classifyRegisterBits(allOnes, allZeros, testVal, afterWrite uint32) (rwMask, w1cMask uint32) {
	rwMask = allOnes ^ allZeros
	if rwMask != 0 {
		w1cMask = testVal & ^afterWrite & rwMask
	}
	return
}

// probeOneRegister does the write-readback dance on one DWORD.
func probeOneRegister(mem []byte, offset uint32) BARProbeResult {
	off := int(offset)

	// snapshot
	original := binary.LittleEndian.Uint32(mem[off : off+4])

	// all-ones
	binary.LittleEndian.PutUint32(mem[off:off+4], 0xFFFFFFFF)
	allOnes := binary.LittleEndian.Uint32(mem[off : off+4])

	// all-zeros
	binary.LittleEndian.PutUint32(mem[off:off+4], 0x00000000)
	allZeros := binary.LittleEndian.Uint32(mem[off : off+4])

	// W1C probe: write 1s to writable bits and read back, to see which self-clear.
	rwMask := allOnes ^ allZeros
	var testVal, afterWrite uint32
	if rwMask != 0 {
		testVal = original | rwMask
		binary.LittleEndian.PutUint32(mem[off:off+4], testVal)
		afterWrite = binary.LittleEndian.Uint32(mem[off : off+4])
	}

	// put it back
	binary.LittleEndian.PutUint32(mem[off:off+4], original)

	_, w1cMask := classifyRegisterBits(allOnes, allZeros, testVal, afterWrite)

	return BARProbeResult{
		Offset:    offset,
		Original:  original,
		RWMask:    rwMask,
		W1CMask:   w1cMask,
		MaybeRW1C: w1cMask != 0,
	}
}
