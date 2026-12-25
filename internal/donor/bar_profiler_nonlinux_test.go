//go:build !linux

package donor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBARProfilerRequiresLinux(t *testing.T) {
	for _, tc := range []struct {
		name     string
		profiler *BARProfiler
	}{
		{name: "read-only", profiler: NewBARProfiler()},
		{name: "active", profiler: NewActiveBARProfiler()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "resource0")
			want := []byte{0x78, 0x56, 0x34, 0x12}
			if err := os.WriteFile(path, want, 0644); err != nil {
				t.Fatal(err)
			}

			profile, err := tc.profiler.ProfileBAR(path, 0, len(want))
			if err == nil || !strings.Contains(err.Error(), "requires Linux") {
				t.Fatalf("ProfileBAR returned err=%v, want Linux requirement", err)
			}
			if profile != nil {
				t.Fatalf("unsupported profiling returned a profile: %+v", profile)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatal("unsupported profiling changed the resource")
			}
		})
	}
}
