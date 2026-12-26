package devicemodel

import (
	"slices"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/donor"
)

func TestBuildConfidenceDoesNotCallSnapshotsMeasured(t *testing.T) {
	const measured = "BAR access behavior measured by probe"
	snapshot := &donor.BARProfile{Method: donor.ProfileMethodSnapshot}
	probe := &donor.BARProfile{Method: donor.ProfileMethodWriteProbe}
	for _, tc := range []struct {
		name         string
		profiles     map[int]*donor.BARProfile
		overall      ConfidenceLevel
		wantMeasured bool
	}{
		{"snapshot", map[int]*donor.BARProfile{0: snapshot}, ConfidenceInferred, false},
		{"write probe", map[int]*donor.BARProfile{0: probe}, ConfidenceMeasured, true},
		{"mixed", map[int]*donor.BARProfile{0: probe, 2: snapshot}, ConfidenceInferred, true},
	} {
		got := buildConfidence(&donor.DeviceContext{BARProfiles: tc.profiles})
		if got.Overall != tc.overall || slices.Contains(got.Evidence, measured) != tc.wantMeasured {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}
