//go:build linux

package donor

import (
	"os"
	"path/filepath"
	"testing"
)

func writeNVMeSysfs(t *testing.T, base, bdfStr, model, serial, fw string) {
	t.Helper()
	nvmeDir := filepath.Join(base, bdfStr, "nvme", "nvme0")
	if err := os.MkdirAll(nvmeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, val := range map[string]string{
		"model":        model,
		"serial":       serial,
		"firmware_rev": fw,
	} {
		if err := os.WriteFile(filepath.Join(nvmeDir, name), []byte(val+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
