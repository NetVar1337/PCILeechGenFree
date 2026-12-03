//go:build !linux

package donor

import "fmt"

func (p *BARProfiler) ProfileBAR(resourcePath string, barIndex, maxSize int) (*BARProfile, error) {
	return nil, fmt.Errorf("BAR profiling requires Linux")
}
