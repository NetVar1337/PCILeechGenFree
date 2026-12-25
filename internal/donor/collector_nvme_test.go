package donor

import (
	"testing"

	"github.com/sercanarga/pcileechgen/internal/pci"
)

func TestCollector_collectNVMeIdentity_NonNVMeReturnsNil(t *testing.T) {
	c := NewCollector()
	bdf, _ := pci.ParseBDF("0000:01:00.0")
	if id := c.collectNVMeIdentity(bdf, 0x010601, nil); id != nil { // SATA AHCI
		t.Errorf("expected nil identity for non-NVMe class, got %+v", id)
	}
}
