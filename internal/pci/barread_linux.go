//go:build linux

package pci

import (
	"os"
	"syscall"
)

func readBARResourceMmap(f *os.File, size int) ([]byte, error) {
	pageSize := os.Getpagesize()
	mmapSize := ((size + pageSize - 1) / pageSize) * pageSize
	mapped, err := syscall.Mmap(int(f.Fd()), 0, mmapSize, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}

	data := make([]byte, size)
	copy(data, mapped)
	if err := syscall.Munmap(mapped); err != nil {
		return nil, err
	}
	return data, nil
}
