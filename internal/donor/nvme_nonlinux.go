//go:build !linux

package donor

import (
	"fmt"

	"github.com/sercanarga/pcileechgen/internal/pci"
)

func (sr *SysfsReader) ReadNVMeRawIdentify(bdf pci.BDF, cns uint32, nsid uint32) ([]byte, error) {
	return nil, fmt.Errorf("NVMe identify ioctl requires Linux")
}
