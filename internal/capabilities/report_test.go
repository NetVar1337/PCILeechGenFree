package capabilities_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/capabilities"
	"github.com/sercanarga/pcileechgen/internal/firmware/devclass"
)

func TestReportCoversRegistryInOrder(t *testing.T) {
	report := capabilities.NewReport()
	ids := make([]string, 0, len(report.Models))
	for _, model := range report.Models {
		ids = append(ids, model.ID)
		if strings.TrimSpace(model.Name) == "" {
			t.Errorf("%s has no display name", model.ID)
		}
		if len(model.Limitations) == 0 {
			t.Errorf("%s omits implementation limitations", model.ID)
		}
		for _, limitation := range model.Limitations {
			if strings.TrimSpace(limitation) == "" {
				t.Errorf("%s has an empty limitation", model.ID)
			}
		}
		if len(model.Evidence) == 0 {
			t.Errorf("%s omits its evidence", model.ID)
		}
		for _, evidence := range model.Evidence {
			if evidence.Kind == "" || evidence.Reference == "" || evidence.Scope == "" {
				t.Errorf("%s has unusable evidence: %+v", model.ID, evidence)
			}
		}
	}
	if !reflect.DeepEqual(ids, devclass.AllClasses()) {
		t.Fatalf("report IDs/order %v differ from registry %v", ids, devclass.AllClasses())
	}
}

func TestVerificationClaimsRequireBoundedHistoricalEvidence(t *testing.T) {
	revision := regexp.MustCompile(`^[0-9a-f]{40}$`)
	for _, model := range capabilities.NewReport().Models {
		t.Run(model.ID, func(t *testing.T) {
			switch model.ImplementationStatus {
			case "partial", "unknown":
			default:
				t.Errorf("unsupported implementation maturity claim %q", model.ImplementationStatus)
			}
			var hasResult, hasDeclaration, hasTarget, hasHardwareResult bool
			for _, evidence := range model.Evidence {
				switch evidence.Kind {
				case "historical-ci":
					hasResult = true
					if !revision.MatchString(evidence.SourceRevision) {
						t.Errorf("historical result lacks exact source revision: %+v", evidence)
					}
					if !strings.HasPrefix(evidence.Reference, "https://github.com/NetVar1337/PCILeechGenFree/actions/runs/") {
						t.Errorf("historical result lacks CI record: %+v", evidence)
					}
					if !strings.Contains(evidence.Scope, "current checkout is not certified") {
						t.Errorf("historical result omits checkout qualification: %+v", evidence)
					}
				case "hardware-result":
					hasHardwareResult = true
					if !revision.MatchString(evidence.SourceRevision) || evidence.Reference == "" || evidence.Scope == "" {
						t.Errorf("hardware result lacks scoped physical-test provenance: %+v", evidence)
					}
				case "test-declaration":
					hasDeclaration = true
					if !revision.MatchString(evidence.SourceRevision) {
						t.Errorf("test declaration lacks its historical source revision: %+v", evidence)
					}
				case "test-target":
					hasTarget = true
					if model.VerificationStatus == "software-tested" && !strings.HasPrefix(evidence.Reference, "vfio-user/Makefile:") {
						t.Errorf("native software status has a non-native target: %+v", evidence)
					}
				}
			}
			if model.VerificationStatus == "simulation-tested" || model.VerificationStatus == "software-tested" {
				if !hasResult || !hasDeclaration || !hasTarget {
					t.Error("tested status requires a historical result, scoped declaration, and executed target; a test file alone is insufficient")
				}
			} else if model.VerificationStatus == "hardware-verified" {
				if !hasHardwareResult {
					t.Error("hardware-verified status requires explicit physical-test provenance")
				}
			} else if model.VerificationStatus != "not-verified" {
				t.Errorf("unsupported verification claim %q", model.VerificationStatus)
			}
		})
	}
}

func TestVerificationLevelsMatchEvidenceScope(t *testing.T) {
	for _, model := range capabilities.NewReport().Models {
		var hasNativeTarget, hasRTLTarget bool
		for _, evidence := range model.Evidence {
			if evidence.Kind != "test-target" {
				continue
			}
			hasNativeTarget = hasNativeTarget || strings.HasPrefix(evidence.Reference, "vfio-user/Makefile:")
			hasRTLTarget = hasRTLTarget || strings.HasPrefix(evidence.Reference, "Makefile:cocotb-test-stable")
		}
		switch model.VerificationStatus {
		case "software-tested":
			if !hasNativeTarget {
				t.Errorf("%s claims native software coverage without an applicable target", model.ID)
			}
		case "simulation-tested":
			if !hasRTLTarget {
				t.Errorf("%s upgrades non-RTL evidence to simulation coverage", model.ID)
			}
		}
	}
}

func TestReportJSONIsDeterministicAndUsable(t *testing.T) {
	report := capabilities.NewReport()
	first, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(capabilities.NewReport())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("unchanged metadata produced different JSON")
	}

	var document struct {
		SchemaVersion int                          `json:"schema_version"`
		Scope         string                       `json:"scope"`
		Notice        string                       `json:"notice"`
		Models        []map[string]json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(first, &document); err != nil {
		t.Fatal(err)
	}
	if document.SchemaVersion != 1 || document.Scope == "" || document.Notice == "" || len(document.Models) == 0 {
		t.Fatalf("missing usable report envelope: %s", first)
	}
	for _, model := range document.Models {
		for _, key := range []string{"id", "name", "implementation_status", "verification_status", "limitations", "evidence"} {
			if len(model[key]) == 0 || bytes.Equal(model[key], []byte("null")) {
				t.Errorf("model omits non-null schema field %q", key)
			}
		}
	}
	for _, qualification := range []string{
		"Offline, read-only", "no tests or hardware verification are performed",
		"Historical CI", "exact source revision", "does not run checks",
		"current checkout", "physical-test provenance",
		"do not establish completeness",
	} {
		if !strings.Contains(document.Notice, qualification) {
			t.Errorf("notice omits material qualification %q", qualification)
		}
	}
}

func TestCallerMutationCannotChangeLaterReports(t *testing.T) {
	report := capabilities.NewReport()
	before, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Models) == 0 || len(report.Models[0].Limitations) == 0 || len(report.Models[0].Evidence) == 0 {
		t.Fatal("report lacks model detail needed by callers")
	}
	report.Scope = "caller scope"
	report.Notice = "caller notice"
	report.Models[0].ID = "caller id"
	report.Models[0].Name = "caller name"
	report.Models[0].ImplementationStatus = "caller implementation status"
	report.Models[0].VerificationStatus = "caller verification status"
	report.Models[0].Limitations[0] = "caller limitation"
	report.Models[0].Evidence[0].Kind = "caller evidence kind"
	report.Models[0].Evidence[0].Reference = "caller reference"
	report.Models[0].Evidence[0].Scope = "caller evidence scope"
	report.Models[0].Evidence[0].SourceRevision = "caller revision"
	report.Models = append(report.Models, capabilities.Model{ID: "caller addition"})
	after, err := json.Marshal(capabilities.NewReport())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("caller mutation changed a later report")
	}
}
