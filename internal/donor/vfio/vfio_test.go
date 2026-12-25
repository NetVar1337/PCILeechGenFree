package vfio

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeviceDump_ToJSON(t *testing.T) {
	dd := &DeviceDump{
		BDF:             "0000:03:00.0",
		ConfigSpace:     make([]byte, 256),
		ConfigSpaceSize: 256,
		BARContents:     map[int][]byte{0: {0x01, 0x02, 0x03, 0x04}},
		BARInfo: []BARRegion{
			{Index: 0, Size: 4096, Flags: 0x01},
		},
	}

	data, err := dd.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON failed: %v", err)
	}
	s := string(data)
	if len(s) == 0 {
		t.Error("ToJSON should return non-empty data")
	}
	if !containsStr(s, "0000:03:00.0") {
		t.Error("JSON should contain BDF")
	}
}

func TestResolveIOMMUGroup_InvalidDevice(t *testing.T) {
	_, err := ResolveIOMMUGroup("9999:99:99.9")
	if err == nil {
		t.Error("ResolveIOMMUGroup should fail for invalid device")
	}
}

func TestGetIOMMUGroup_InvalidDevice(t *testing.T) {
	_, err := GetIOMMUGroup("9999:99:99.9")
	if err == nil {
		t.Error("GetIOMMUGroup should fail for invalid device")
	}
}

func TestCheckIOMMU_NonLinux(t *testing.T) {
	err := CheckIOMMU()
	if err == nil {
		t.Log("CheckIOMMU succeeded - IOMMU is available (expected on Linux with IOMMU)")
	} else {
		t.Logf("CheckIOMMU: %v (expected on non-Linux or no IOMMU)", err)
	}
}

func TestCheckVFIOModules_NonLinux(t *testing.T) {
	err := CheckVFIOModules()
	if err == nil {
		t.Log("CheckVFIOModules succeeded - VFIO modules loaded")
	} else {
		t.Logf("CheckVFIOModules: %v (expected on non-Linux)", err)
	}
}

func TestBindToVFIO_InvalidDevice(t *testing.T) {
	err := BindToVFIO("9999:99:99.9")
	if err == nil {
		t.Error("BindToVFIO should fail for non-existent device")
	}
}

func TestUnbindFromVFIO_InvalidDevice(t *testing.T) {
	err := UnbindFromVFIO("9999:99:99.9")
	if err == nil {
		t.Log("UnbindFromVFIO succeeded (unexpected)")
	}
}

func TestEnableMemorySpace_NoConfigFile(t *testing.T) {
	tmpDir := t.TempDir()
	SetSysfsBase(tmpDir)
	defer ResetSysfsBase()

	err := EnableMemorySpace("0000:99:99.9")
	if err == nil {
		t.Error("EnableMemorySpace should fail for non-existent device")
	}
}

func TestSetSysfsBase(t *testing.T) {
	original := sysfsBase
	defer func() { sysfsBase = original }()

	SetSysfsBase("/tmp/test")
	if sysfsBase != "/tmp/test" {
		t.Errorf("sysfsBase = %q, want %q", sysfsBase, "/tmp/test")
	}

	ResetSysfsBase()
	if sysfsBase != "/sys/bus/pci/devices" {
		t.Errorf("sysfsBase = %q, want default", sysfsBase)
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestWriteWithDeadline_Completes(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "out")
	err := writeWithDeadline(func() error { return os.WriteFile(p, []byte("x"), 0644) }, p, 5*time.Second)
	if err != nil {
		t.Fatalf("expected nil error for fast write, got %v", err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "x" {
		t.Errorf("wrote %q, want %q", got, "x")
	}
}

// The deadline must fire when the write blocks (as a sysfs write that triggers a
// hung nvme_probe does in TASK_UNINTERRUPTIBLE). The mock blocks on a channel we
// release afterward so no goroutine leaks.
func TestWriteWithDeadline_DeadlineFires(t *testing.T) {
	blocker := make(chan struct{})
	writeReturned := make(chan struct{})
	err := writeWithDeadline(func() error {
		<-blocker // simulate a write parked in a kernel D-state
		close(writeReturned)
		return nil
	}, "test-write", 30*time.Millisecond)
	if err == nil {
		close(blocker)
		t.Fatal("expected a deadline error, got nil")
	}
	if !containsStr(err.Error(), "did not complete") {
		t.Errorf("error should report the write did not complete, got: %v", err)
	}
	close(blocker)  // release the leaked goroutine
	<-writeReturned // ensure it exits (no leak)
}

func TestConfigSpaceReachable_NoConfigFile(t *testing.T) {
	SetSysfsBase(t.TempDir())
	defer ResetSysfsBase()
	if _, err := ConfigSpaceReachable("0000:03:00.0"); err == nil {
		t.Error("expected error when config file is missing")
	}
}

func TestUnbindFromVFIO_BusPathsAreConfigurable(t *testing.T) {
	tmp := t.TempDir()
	SetSysfsBase(tmp)
	SetPciBusPath(tmp)
	defer ResetSysfsBase()

	// Bus helpers append Linux sysfs suffixes; they do not normalize host paths.
	if driversProbePath() != tmp+"/drivers_probe" {
		t.Errorf("driversProbePath = %q", driversProbePath())
	}
	if vfioPCIDriverDir() != tmp+"/drivers/vfio-pci" {
		t.Errorf("driverPath = %q", vfioPCIDriverDir())
	}
}
