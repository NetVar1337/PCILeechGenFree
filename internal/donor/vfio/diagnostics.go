package vfio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sercanarga/pcileechgen/internal/pci"
)

type BARStatus struct {
	Index      int
	Size       uint64
	BytesRead  int
	Accessible bool
	Error      string
}

// CheckPowerState reads D-state from sysfs (D0/D1/D2/D3hot/D3cold).
func CheckPowerState(bdf string) (string, error) {
	path := filepath.Join(sysfsBase, bdf, "power_state")
	data, err := os.ReadFile(path)
	if err != nil {
		return "unknown", fmt.Errorf("cannot read power state: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// ListIOMMUGroupDevices returns all BDFs sharing the same IOMMU group.
func ListIOMMUGroupDevices(bdf string) ([]string, error) {
	groupLink := filepath.Join(sysfsBase, bdf, "iommu_group", "devices")
	entries, err := os.ReadDir(groupLink)
	if err != nil {
		return nil, fmt.Errorf("cannot list IOMMU group devices: %w", err)
	}

	devices := make([]string, 0, len(entries))
	for _, e := range entries {
		devices = append(devices, e.Name())
	}
	return devices, nil
}

// CheckBARAccessibility performs a small read instead of treating open(2) as
// proof that the device responds. No register writes are performed.
func CheckBARAccessibility(bdf string) []BARStatus {
	var results []BARStatus
	for i := range 6 {
		resPath := filepath.Join(sysfsBase, bdf, fmt.Sprintf("resource%d", i))
		info, err := os.Stat(resPath)
		if err != nil || info.Size() == 0 {
			continue
		}
		status := BARStatus{Index: i, Size: uint64(info.Size())}
		data, readErr := pci.ReadBARResourceSnapshot(resPath, 4096)
		status.BytesRead = len(data)
		switch {
		case readErr != nil:
			status.Error = readErr.Error()
			if driver := BoundDriver(bdf); driver != "" && driver != "vfio-pci" {
				status.Error += fmt.Sprintf(" (native driver %q may exclusively own this BAR)", driver)
			}
		case len(data) == 0:
			status.Error = "read returned no data"
		case allBytesFF(data):
			status.Error = "read returned all 0xFF (device asleep, decode disabled, or not responding)"
		default:
			status.Accessible = true
		}
		results = append(results, status)
	}
	return results
}

func allBytesFF(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	for _, b := range data {
		if b != 0xFF {
			return false
		}
	}
	return true
}

type DiagnosticResult struct {
	Name    string
	Passed  bool
	Message string
}

// RunDiagnostics runs the full VFIO readiness check suite.
func RunDiagnostics(bdf string) []DiagnosticResult {
	var results []DiagnosticResult

	if err := CheckIOMMU(); err != nil {
		results = append(results, DiagnosticResult{"IOMMU", false, err.Error()})
	} else {
		results = append(results, DiagnosticResult{"IOMMU", true, "IOMMU is enabled"})
	}

	if err := CheckVFIOModules(); err != nil {
		results = append(results, DiagnosticResult{"VFIO Modules", false, err.Error()})
	} else {
		results = append(results, DiagnosticResult{"VFIO Modules", true, "vfio and vfio-pci loaded"})
	}

	group, err := GetIOMMUGroup(bdf)
	if err != nil {
		results = append(results, DiagnosticResult{"IOMMU Group", false, err.Error()})
	} else {
		results = append(results, DiagnosticResult{"IOMMU Group", true, fmt.Sprintf("group %d", group)})
	}

	groupDevs, err := ListIOMMUGroupDevices(bdf)
	if err == nil && len(groupDevs) > 1 {
		others := []string{}
		for _, d := range groupDevs {
			if d != bdf {
				others = append(others, d)
			}
		}
		if len(others) > 0 {
			results = append(results, DiagnosticResult{
				"Group Isolation", false,
				fmt.Sprintf("shared IOMMU group with %d other device(s): %s - all must be unbound or on vfio-pci",
					len(others), strings.Join(others, ", ")),
			})
		}
	} else if err == nil {
		results = append(results, DiagnosticResult{"Group Isolation", true, "device is alone in its IOMMU group"})
	}

	ps, err := CheckPowerState(bdf)
	if err == nil {
		if ps == "D0" {
			results = append(results, DiagnosticResult{"Power State", true, "D0 (active)"})
		} else {
			results = append(results, DiagnosticResult{
				"Power State", false,
				fmt.Sprintf("%s - device must be in D0 for reliable reads. Try: echo on | sudo tee /sys/bus/pci/devices/%s/power/control", ps, bdf),
			})
		}
	}

	if IsBoundToVFIO(bdf) {
		results = append(results, DiagnosticResult{"Driver", true, "vfio-pci"})
	} else {
		driverLink, err := os.Readlink(filepath.Join(sysfsBase, bdf, "driver"))
		if err == nil {
			drv := filepath.Base(driverLink)
			results = append(results, DiagnosticResult{
				"Driver", false,
				fmt.Sprintf("currently bound to %q - run: pcileechgen build --bdf %s (auto-binds)", drv, bdf),
			})
		} else {
			results = append(results, DiagnosticResult{"Driver", true, "no driver bound (ready for vfio-pci)"})
		}
	}

	barStatuses := CheckBARAccessibility(bdf)
	for _, bs := range barStatuses {
		if bs.Accessible {
			results = append(results, DiagnosticResult{
				fmt.Sprintf("BAR%d", bs.Index), true,
				fmt.Sprintf("read %d bytes successfully (BAR size %d)", bs.BytesRead, bs.Size),
			})
		} else {
			results = append(results, DiagnosticResult{
				fmt.Sprintf("BAR%d", bs.Index), false,
				fmt.Sprintf("not accessible: %s", bs.Error),
			})
		}
	}

	return results
}
