package main

import (
	"strings"
	"testing"
)

func TestLoadDonorContext_RejectsInvalidSnapshots(t *testing.T) {
	previous := buildOpts
	t.Cleanup(func() { buildOpts = previous })
	for _, tc := range []struct {
		opts buildFlags
		want string
	}{
		{buildFlags{bdf: "0000:03:00.0", snapshots: -1}, "between 1 and"},
		{buildFlags{bdf: "0000:03:00.0", snapshots: 33}, "between 1 and"},
		{buildFlags{fromJSON: "device_context.json", snapshots: 2}, "live donor"},
	} {
		buildOpts = tc.opts
		if _, err := loadDonorContext(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: error = %v, want %q", tc.opts, err, tc.want)
		}
	}
}
