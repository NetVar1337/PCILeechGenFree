//go:build linux

package donor

import (
	"fmt"
	"log/slog"
	"os"
	"syscall"
	"time"
)

// ProfileBAR profiles each complete DWORD in a BAR.
func (p *BARProfiler) ProfileBAR(resourcePath string, barIndex, maxSize int) (*BARProfile, error) {
	flags := os.O_RDONLY
	prot := syscall.PROT_READ
	mode := "read-only"
	if p != nil && p.active {
		flags = os.O_RDWR
		prot |= syscall.PROT_WRITE
		mode = "active"
	}
	f, err := os.OpenFile(resourcePath, flags, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to open BAR%d for %s profiling: %w", barIndex, mode, err)
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to stat BAR%d: %w", barIndex, err)
	}

	size := int(fi.Size())
	if size == 0 {
		return nil, fmt.Errorf("BAR%d resource file is empty", barIndex)
	}
	if size > maxSize {
		size = maxSize
	}
	pageSize := os.Getpagesize()
	mmapSize := ((size + pageSize - 1) / pageSize) * pageSize

	mapped, err := syscall.Mmap(int(f.Fd()), 0, mmapSize, prot, syscall.MAP_SHARED)
	if err != nil {
		return nil, fmt.Errorf("mmap %s failed for BAR%d: %w", mode, barIndex, err)
	}
	defer func() {
		if unmapErr := syscall.Munmap(mapped); unmapErr != nil {
			_ = unmapErr
		}
	}()

	profile := &BARProfile{BarIndex: barIndex, Size: size}
	if p != nil && p.active {
		profile.Method = ProfileMethodWriteProbe
		profile.Probes = probeRegisters(mapped, size)
	} else {
		profile.Method = ProfileMethodSnapshot
		profile.Probes = snapshotRegisters(mapped, size)
		if p != nil && p.snapshots > 1 {
			profile.Snapshots = repeatSnapshots(profile.Probes, p.snapshots, func() []BARProbeResult {
				time.Sleep(snapshotInterval)
				return snapshotRegisters(mapped, size)
			})
			if profile.Snapshots < p.snapshots {
				slog.Warn("device stopped responding during repeated snapshots; keeping earlier reads",
					"bar", barIndex, "completed", profile.Snapshots, "requested", p.snapshots)
			}
		}
	}
	return profile, nil
}
