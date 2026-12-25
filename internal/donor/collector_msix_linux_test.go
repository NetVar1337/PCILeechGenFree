//go:build linux

package donor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/pci"
)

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
