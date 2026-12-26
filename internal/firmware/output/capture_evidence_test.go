package output

import (
	"testing"

	"github.com/sercanarga/pcileechgen/internal/donor"
	"github.com/sercanarga/pcileechgen/internal/firmware/barmodel"
	"github.com/sercanarga/pcileechgen/internal/firmware/devicemodel"
)

func TestGeneratedRegistersReportAccessEvidence(t *testing.T) {
	for _, tc := range []struct {
		method string
		want   devicemodel.ConfidenceLevel
	}{
		{donor.ProfileMethodSnapshot, devicemodel.ConfidenceUnknown},
		{donor.ProfileMethodWriteProbe, devicemodel.ConfidenceMeasured},
	} {
		profile := &donor.BARProfile{Size: 4096, Method: tc.method, Probes: []donor.BARProbeResult{
			{Offset: 0x14, Original: 0x00460000},
			{Offset: 0xF00, Original: 0xCAFE0001},
		}}
		if tc.method == donor.ProfileMethodWriteProbe {
			profile.Probes[0].RWMask = 0x00FFFFF1
		}
		model := &devicemodel.Model{}
		generated := barmodel.BuildBARModel(nil, 0x010802, profile)
		applyGeneratedBARModels(model, []*barmodel.BARModel{generated})

		confidence := make(map[uint64]devicemodel.ConfidenceLevel)
		for _, r := range model.Registers {
			confidence[r.Offset] = r.Confidence
		}
		if confidence[0xF00] != tc.want {
			t.Errorf("%s: captured register confidence = %q, want %q", tc.method, confidence[0xF00], tc.want)
		}
		if tc.method == donor.ProfileMethodSnapshot && confidence[0x14] != devicemodel.ConfidenceSpecified {
			t.Errorf("spec register confidence = %q, want specified", confidence[0x14])
		}
	}
}
