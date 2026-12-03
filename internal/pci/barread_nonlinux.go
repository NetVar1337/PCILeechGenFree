//go:build !linux

package pci

import (
	"fmt"
	"os"
)

func readBARResourceMmap(f *os.File, size int) ([]byte, error) {
	return nil, fmt.Errorf("BAR mmap requires Linux")
}
