package donor

import (
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/pci"
)

func TestBARProfileAccessMeasured(t *testing.T) {
	readOnly := []BARProbeResult{{Original: 1}}
	writable := []BARProbeResult{{Original: 1, RWMask: 1}}
	tests := []struct {
		name    string
		profile *BARProfile
		want    bool
	}{
		{"nil", nil, false},
		{"snapshot", &BARProfile{Method: ProfileMethodSnapshot, Probes: readOnly}, false},
		{"write probe without writable bits", &BARProfile{Method: ProfileMethodWriteProbe, Probes: readOnly}, true},
		{"older capture with zero masks", &BARProfile{Probes: readOnly}, false},
		{"older capture with masks", &BARProfile{Probes: writable}, true},
		{"buffer probe", ProfileBARFromBuffer(make([]byte, 4), 0), true},
	}
	for _, tc := range tests {
		if got := tc.profile.AccessMeasured(); got != tc.want {
			t.Errorf("%s: AccessMeasured = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDeviceContextProfileMethod(t *testing.T) {
	tests := []struct {
		method  string
		rwMask  uint32
		wantErr string
	}{
		{"", 0, ""},
		{ProfileMethodSnapshot, 0, ""},
		{ProfileMethodWriteProbe, 1, ""},
		{ProfileMethodSnapshot, 1, "contains write masks"},
		{"guess", 0, "unknown profile method"},
	}
	for _, tc := range tests {
		ctx := &DeviceContext{ConfigSpace: pci.NewConfigSpace(), BARProfiles: map[int]*BARProfile{
			0: {Size: 4, Method: tc.method, Probes: []BARProbeResult{{Original: 1, RWMask: tc.rwMask}}},
		}}
		data, err := ctx.ToJSON()
		if err != nil {
			t.Fatal(err)
		}
		got, err := FromJSON(data)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("method %q: error = %v, want %q", tc.method, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("method %q: %v", tc.method, err)
		} else if got.BARProfiles[0].Method != tc.method {
			t.Errorf("method = %q, want %q", got.BARProfiles[0].Method, tc.method)
		}
	}
}
