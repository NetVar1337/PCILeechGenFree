package donor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/pci"
)

func msixTestConfig() *pci.ConfigSpace {
	cs := pci.NewConfigSpace()
	cs.Size = pci.ConfigSpaceLegacySize
	cs.WriteU16(0x06, 0x0010)
	cs.WriteU8(0x34, 0x40)
	cs.WriteU8(0x40, pci.CapIDMSIX)
	cs.WriteU16(0x42, 0x0003) // four vectors
	cs.WriteU32(0x44, 0x00000004)
	cs.WriteU32(0x48, 0x00000804)
	return cs
}

func TestCollectMSIXData_AllFFTableUsesMaskedDefaults(t *testing.T) {
	c := &Collector{}
	contents := map[int][]byte{4: makeAllFF(0x1000)}
	data := c.collectMSIXData(msixTestConfig(), contents)
	if data == nil || data.TableSize != 4 {
		t.Fatalf("MSI-X metadata = %+v", data)
	}
	if data.Entries != nil {
		t.Fatalf("all-0xFF table produced %d fabricated entries", len(data.Entries))
	}
}

func TestCollectMSIXData_PreservesValidTable(t *testing.T) {
	bar := make([]byte, 0x1000)
	for i := 0; i < 4; i++ {
		bar[i*16+12] = 0x01 // masked
	}
	data := (&Collector{}).collectMSIXData(msixTestConfig(), map[int][]byte{4: bar})
	if len(data.Entries) != 4 || data.Entries[0].Control != 1 {
		t.Fatalf("valid MSI-X entries = %+v", data.Entries)
	}
}

func TestCollectFailureReturnsPartialContextAndActionableError(t *testing.T) {
	base := createMockSysfs(t)
	bdf, _ := pci.ParseBDF("0000:03:00.0")
	if err := os.WriteFile(filepath.Join(base, bdf.String(), "resource0"), makeAllFF(4096), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/sys/bus/pci/drivers/r8169", filepath.Join(base, bdf.String(), "driver")); err != nil {
		t.Fatal(err)
	}

	ctx, err := NewCollectorWithSysfs(NewSysfsReaderWithPath(base)).Collect(bdf)
	if err == nil || ctx == nil {
		t.Fatalf("Collect returned ctx=%p err=%v, want partial context and failure", ctx, err)
	}
	if strings.Contains(err.Error(), "IOMMU/VT-d") {
		t.Errorf("CPU MMIO failure misleadingly blames IOMMU: %v", err)
	}
	if !strings.Contains(err.Error(), "pcileechgen check") {
		t.Errorf("error lacks diagnostic next step: %v", err)
	}
}

func TestValidateBARContents_PrimaryEthernetBARCannotBeReplacedByMSIXBAR(t *testing.T) {
	ctx := &DeviceContext{
		Device: pci.PCIDevice{ClassCode: 0x020000},
		BARs: []pci.BAR{
			{Index: 2, Type: pci.BARTypeMem64, Size: 4096},
			{Index: 4, Type: pci.BARTypeMem64, Size: 16384},
		},
		BARContents: map[int][]byte{
			2: makeAllFF(4096),
			4: {0, 0, 0, 1},
		},
	}
	err := (&Collector{}).validateBARContents(ctx)
	if err == nil || !strings.Contains(err.Error(), "primary memory BAR2") {
		t.Fatalf("primary BAR2 failure = %v", err)
	}
}
