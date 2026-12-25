package vfio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDeviceDump_ToJSON(t *testing.T) {
	dd := &DeviceDump{
		BDF:             "0000:03:00.0",
		ConfigSpace:     []byte{0x00, 0x01, 0x7f, 0x80, 0xff, 0x00},
		ConfigSpaceSize: 6,
		BARContents: map[int][]byte{
			0: {0x00, 0x7f, 0x80, 0xff},
			5: {0xde, 0xad, 0x00, 0xbe, 0xef},
		},
		BARInfo: []BARRegion{
			{Index: 0, Size: 4096, Flags: 0x01},
			{Index: 5, Size: 1<<53 + 1, Flags: 0x80000001},
		},
	}

	data, err := dd.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON failed: %v", err)
	}

	// Decode against an independent wire schema so changing the production
	// JSON tags or byte representation cannot hide behind a round trip.
	type barJSON struct {
		Index int    `json:"index"`
		Size  uint64 `json:"size"`
		Flags uint32 `json:"flags"`
	}
	type dumpJSON struct {
		BDF             string            `json:"bdf"`
		ConfigSpace     string            `json:"config_space"`
		ConfigSpaceSize int               `json:"config_space_size"`
		BARContents     map[string]string `json:"bar_contents"`
		BARs            []barJSON         `json:"bars"`
	}
	var got dumpJSON
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode wire JSON: %v", err)
	}
	want := dumpJSON{
		BDF:             "0000:03:00.0",
		ConfigSpace:     "AAF/gP8A",
		ConfigSpaceSize: 6,
		BARContents: map[string]string{
			"0": "AH+A/w==",
			"5": "3q0Avu8=",
		},
		BARs: []barJSON{
			{Index: 0, Size: 4096, Flags: 0x01},
			{Index: 5, Size: 9007199254740993, Flags: 0x80000001},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wire JSON = %#v, want %#v", got, want)
	}

	var decoded DeviceDump
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode DeviceDump: %v", err)
	}
	if !reflect.DeepEqual(&decoded, dd) {
		t.Errorf("round trip = %#v, want %#v", &decoded, dd)
	}
}

func TestDeviceDump_ToJSONEmptyCollections(t *testing.T) {
	for _, tc := range []struct {
		name            string
		dump            DeviceDump
		wantConfigSpace string
		wantBARs        string
	}{
		{name: "nil", wantConfigSpace: "null", wantBARs: "null"},
		{
			name: "empty",
			dump: DeviceDump{
				ConfigSpace: []byte{},
				BARContents: map[int][]byte{},
				BARInfo:     []BARRegion{},
			},
			wantConfigSpace: `""`,
			wantBARs:        "[]",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.dump.ToJSON()
			if err != nil {
				t.Fatalf("ToJSON failed: %v", err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatalf("decode JSON fields: %v", err)
			}
			if _, present := fields["bar_contents"]; present {
				t.Errorf("bar_contents must be omitted for %s collections", tc.name)
			}
			for field, want := range map[string]string{
				"bdf":               `""`,
				"config_space":      tc.wantConfigSpace,
				"config_space_size": "0",
				"bars":              tc.wantBARs,
			} {
				got, present := fields[field]
				if !present || string(got) != want {
					t.Errorf("%s = %s (present=%t), want %s", field, got, present, want)
				}
			}
		})
	}
}

func TestDeviceDump_ToJSONPreservesEmptyBARs(t *testing.T) {
	dd := &DeviceDump{BARContents: map[int][]byte{0: nil, 5: {}}}
	data, err := dd.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON failed: %v", err)
	}
	var wire struct {
		BARContents map[string]json.RawMessage `json:"bar_contents"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatalf("decode BAR contents: %v", err)
	}
	for index, want := range map[string]string{"0": "null", "5": `""`} {
		got, present := wire.BARContents[index]
		if !present || string(got) != want {
			t.Errorf("BAR %s = %s (present=%t), want %s", index, got, present, want)
		}
	}

	var decoded DeviceDump
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode DeviceDump: %v", err)
	}
	if !reflect.DeepEqual(decoded.BARContents, dd.BARContents) {
		t.Errorf("BAR contents round trip = %#v, want %#v", decoded.BARContents, dd.BARContents)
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
