package donor

import (
	"path/filepath"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/pci"
)

func TestDeviceContextJSONRoundtrip(t *testing.T) {
	cs := pci.NewConfigSpace()
	cs.Size = 256
	cs.WriteU16(0x00, 0x8086)
	cs.WriteU16(0x02, 0x1533)

	ctx := &DeviceContext{
		Device: pci.PCIDevice{
			BDF:      pci.BDF{Domain: 0, Bus: 3, Device: 0, Function: 0},
			VendorID: 0x8086,
			DeviceID: 0x1533,
		},
		ConfigSpace: cs,
		BARs: []pci.BAR{
			{Index: 0, Type: pci.BARTypeMem32, Address: 0xFE000000, Size: 1048576},
		},
	}

	jsonData, err := ctx.ToJSON()
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := FromJSON(jsonData)
	if err != nil {
		t.Fatal(err)
	}

	if loaded.Device.VendorID != 0x8086 {
		t.Errorf("roundtrip VendorID = 0x%04x, want 0x8086", loaded.Device.VendorID)
	}
	if loaded.ConfigSpace.VendorID() != 0x8086 {
		t.Errorf("roundtrip ConfigSpace.VendorID = 0x%04x, want 0x8086", loaded.ConfigSpace.VendorID())
	}
}

func TestDeviceContextJSONWithBARContents(t *testing.T) {
	cs := pci.NewConfigSpace()
	cs.Size = 256
	cs.WriteU16(0x00, 0x8086)
	cs.WriteU16(0x02, 0x1533)

	barContent := make([]byte, 64)
	barContent[0] = 0xDE
	barContent[1] = 0xAD
	barContent[63] = 0xFF

	ctx := &DeviceContext{
		Device: pci.PCIDevice{
			BDF:      pci.BDF{Domain: 0, Bus: 3, Device: 0, Function: 0},
			VendorID: 0x8086,
			DeviceID: 0x1533,
		},
		ConfigSpace: cs,
		BARs: []pci.BAR{
			{Index: 0, Type: pci.BARTypeMem32, Address: 0xFE000000, Size: 4096},
		},
		BARContents: map[int][]byte{
			0: barContent,
		},
	}

	jsonData, err := ctx.ToJSON()
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := FromJSON(jsonData)
	if err != nil {
		t.Fatal(err)
	}

	if len(loaded.BARContents) != 1 {
		t.Fatalf("BARContents roundtrip: got %d entries, want 1", len(loaded.BARContents))
	}
	if loaded.BARContents[0][0] != 0xDE || loaded.BARContents[0][1] != 0xAD {
		t.Errorf("BARContents[0] header mismatch: got %x %x", loaded.BARContents[0][0], loaded.BARContents[0][1])
	}
	if loaded.BARContents[0][63] != 0xFF {
		t.Errorf("BARContents[0][63] = 0x%02x, want 0xFF", loaded.BARContents[0][63])
	}
}

func TestSaveAndLoadContext(t *testing.T) {
	cs := pci.NewConfigSpace()
	cs.Size = 256
	cs.WriteU16(0x00, 0x1912)
	cs.WriteU16(0x02, 0x0014)

	ctx := &DeviceContext{
		ToolVersion: "test",
		Device: pci.PCIDevice{
			BDF:      pci.BDF{Domain: 0, Bus: 1, Device: 0, Function: 0},
			VendorID: 0x1912,
			DeviceID: 0x0014,
		},
		ConfigSpace: cs,
	}

	tmpFile := filepath.Join(t.TempDir(), "ctx.json")

	if err := SaveContext(ctx, tmpFile); err != nil {
		t.Fatalf("SaveContext failed: %v", err)
	}

	loaded, err := LoadContext(tmpFile)
	if err != nil {
		t.Fatalf("LoadContext failed: %v", err)
	}

	if loaded.Device.VendorID != 0x1912 {
		t.Errorf("VendorID = 0x%04x, want 0x1912", loaded.Device.VendorID)
	}
	if loaded.Device.DeviceID != 0x0014 {
		t.Errorf("DeviceID = 0x%04x, want 0x0014", loaded.Device.DeviceID)
	}
	if loaded.ToolVersion != "test" {
		t.Errorf("ToolVersion = %q, want 'test'", loaded.ToolVersion)
	}
}

func TestLoadContextInvalidFile(t *testing.T) {
	// Non-existent file
	_, err := LoadContext("/nonexistent/path/ctx.json")
	if err == nil {
		t.Error("LoadContext should fail for missing file")
	}
}

func TestFromJSONInvalid(t *testing.T) {
	_, err := FromJSON([]byte("not json"))
	if err == nil {
		t.Error("FromJSON should fail for invalid JSON")
	}
}

func TestProfileBARFromBuffer(t *testing.T) {
	buf := make([]byte, 64) // 16 DWORDs

	// Set some registers with known values
	buf[0] = 0x78
	buf[1] = 0x56
	buf[2] = 0x34
	buf[3] = 0x12

	profile := ProfileBARFromBuffer(buf, 0)
	if profile == nil {
		t.Fatal("ProfileBARFromBuffer should not return nil")
	}
	if profile.BarIndex != 0 {
		t.Errorf("BarIndex = %d, want 0", profile.BarIndex)
	}
	if profile.Size != 64 {
		t.Errorf("Size = %d, want 64", profile.Size)
	}
	if len(profile.Probes) != 16 {
		t.Errorf("Probes = %d, want 16", len(profile.Probes))
	}
	// First probe should have Original value
	if profile.Probes[0].Offset != 0 {
		t.Errorf("First probe offset = %d, want 0", profile.Probes[0].Offset)
	}
}

func TestProfileBARFromBuffer_Empty(t *testing.T) {
	buf := make([]byte, 0)
	profile := ProfileBARFromBuffer(buf, 1)
	if profile == nil {
		t.Fatal("ProfileBARFromBuffer should not return nil for empty buffer")
	}
	if len(profile.Probes) != 0 {
		t.Errorf("Empty buffer should have 0 probes, got %d", len(profile.Probes))
	}
}

func TestNewBARProfiler(t *testing.T) {
	p := NewBARProfiler()
	if p == nil {
		t.Error("NewBARProfiler should not return nil")
	}
}

func TestProfileBAR_InvalidPath(t *testing.T) {
	p := NewBARProfiler()
	_, err := p.ProfileBAR("/nonexistent/resource", 0, 4096)
	if err == nil {
		t.Error("ProfileBAR should fail with invalid path")
	}
}

func TestBarCriticalClass(t *testing.T) {
	// NVMe and xHCI should be critical
	if !barCriticalClass(0x010802) {
		t.Error("NVMe should be BAR-critical")
	}
	if barCriticalClass(0x010800) {
		t.Error("non-NVMe progIF should not be BAR-critical")
	}
	if !barCriticalClass(0x0C0330) {
		t.Error("xHCI should be BAR-critical")
	}
	if barCriticalClass(0x0C0320) {
		t.Error("non-xHCI progIF should not be BAR-critical")
	}
	if !barCriticalClass(0x020000) {
		t.Error("Ethernet should be BAR-critical")
	}
	if barCriticalClass(0xFF0000) {
		t.Error("Unknown class should not be BAR-critical")
	}
}
