//go:build !linux

package vfio

import "fmt"

func Collect(bdf string) (*DeviceDump, error) {
	return nil, fmt.Errorf("VFIO collection requires Linux")
}

func CollectToFile(bdf, outputPath string) error {
	return fmt.Errorf("VFIO collection requires Linux")
}
