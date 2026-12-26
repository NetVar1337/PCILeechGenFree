package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/capabilities"
)

func executeCapabilities(args ...string) (string, string, error) {
	cmd := newCapabilitiesCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func decodeCapabilities(t *testing.T, output string) capabilities.Report {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	var report capabilities.Report
	if err := decoder.Decode(&report); err != nil {
		t.Fatalf("decode capabilities JSON: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("unexpected trailing JSON output: %v", err)
	}
	return report
}

func TestCapabilitiesFormatsPreserveReport(t *testing.T) {
	text, stderr, err := executeCapabilities()
	if err != nil {
		t.Fatalf("text report: %v", err)
	}
	if stderr != "" {
		t.Fatalf("text report wrote stderr: %q", stderr)
	}
	jsonOutput, stderr, err := executeCapabilities("--json")
	if err != nil {
		t.Fatalf("JSON report: %v", err)
	}
	if stderr != "" {
		t.Fatalf("JSON report wrote stderr: %q", stderr)
	}

	expected := capabilities.NewReport()
	actual := decodeCapabilities(t, jsonOutput)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("JSON does not preserve the report:\ngot: %+v\nwant: %+v", actual, expected)
	}
	assertContains := func(fragment string) {
		t.Helper()
		if !strings.Contains(text, fragment) {
			t.Errorf("text report missing %q", fragment)
		}
	}
	assertContains(fmt.Sprintf("Schema version: %d", actual.SchemaVersion))
	assertContains("Scope: " + actual.Scope)
	assertContains("Notice: " + actual.Notice)
	for _, model := range actual.Models {
		assertContains(model.Name + " (" + model.ID + ")")
		assertContains("Implementation status: " + model.ImplementationStatus)
		assertContains("Verification status: " + model.VerificationStatus)
		for _, limitation := range model.Limitations {
			assertContains(limitation)
		}
		for _, evidence := range model.Evidence {
			assertContains("Kind: " + evidence.Kind)
			assertContains("Reference: " + evidence.Reference)
			assertContains("Scope: " + evidence.Scope)
			if evidence.SourceRevision != "" {
				assertContains("Source revision: " + evidence.SourceRevision)
			}
		}
	}
}

func TestCapabilitiesConservativeClaims(t *testing.T) {
	output, _, err := executeCapabilities("--json")
	if err != nil {
		t.Fatal(err)
	}
	report := decodeCapabilities(t, output)
	global := strings.ToLower(report.Scope + " " + report.Notice)
	for _, fragment := range []string{"offline", "historical", "hardware", "current checkout"} {
		if !strings.Contains(global, fragment) {
			t.Errorf("global evidence limits missing %q: %s", fragment, global)
		}
	}
	boundedModels := map[string]bool{"nvme": false, "xhci": false}
	for _, model := range report.Models {
		switch model.VerificationStatus {
		case "not-verified", "simulation-tested", "software-tested":
		case "hardware-verified":
			hasPhysicalEvidence := false
			for _, evidence := range model.Evidence {
				if evidence.Kind == "hardware-result" && evidence.SourceRevision != "" && evidence.Scope != "" && evidence.Reference != "" {
					hasPhysicalEvidence = true
				}
			}
			if !hasPhysicalEvidence {
				t.Errorf("%s claims hardware verification without physical-test provenance", model.ID)
			}
		default:
			t.Errorf("%s claims verification beyond the available software evidence: %q", model.ID, model.VerificationStatus)
		}
		if _, bounded := boundedModels[model.ID]; bounded {
			boundedModels[model.ID] = true
			if !strings.Contains(model.ImplementationStatus, "partial") {
				t.Errorf("%s does not expose its partial implementation: %q", model.ID, model.ImplementationStatus)
			}
			if len(model.Limitations) == 0 {
				t.Errorf("%s omits its known implementation limitations", model.ID)
			}
		}
		if model.VerificationStatus == "simulation-tested" || model.VerificationStatus == "software-tested" {
			hasRevisionScope := false
			for _, evidence := range model.Evidence {
				if evidence.Kind == "historical-ci" && evidence.SourceRevision != "" && evidence.Scope != "" && evidence.Reference != "" {
					hasRevisionScope = true
				}
			}
			if !hasRevisionScope {
				t.Errorf("%s software verification claim lacks scoped, revision-specific evidence", model.ID)
			}
		}
	}
	for id, found := range boundedModels {
		if !found {
			t.Errorf("report omits the known bounded %s model", id)
		}
	}
}

func TestCapabilitiesRepeatableAndFlagsIsolated(t *testing.T) {
	first, _, err := executeCapabilities("--json")
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := executeCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, "PCILeechGen capabilities\n") || json.Valid([]byte(text)) {
		t.Fatalf("default command inherited another invocation's JSON flag: %q", text)
	}
	second, _, err := executeCapabilities("--json")
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(first)) || first != second {
		t.Fatal("JSON output must be valid and byte-for-byte repeatable")
	}
	repeatedText, _, err := executeCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	if text != repeatedText {
		t.Fatal("text output must be byte-for-byte repeatable")
	}
}

func TestCapabilitiesRejectsArguments(t *testing.T) {
	for _, args := range [][]string{
		{"nvme"},
		{"--json", "nvme"},
		{"--bdf", "0000:03:00.0"},
		{"--device", "nvme"},
		{"--bar-size", "4096"},
		{"--output", "report.json"},
		{"--format", "json"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, _, err := executeCapabilities(args...)
			if err == nil {
				t.Fatal("expected argument rejection")
			}
			if stdout != "" {
				t.Fatalf("rejected arguments produced report output: %q", stdout)
			}
		})
	}
}

type capabilitiesFailWriter struct {
	remaining int
	err       error
}

func (w *capabilitiesFailWriter) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		n := w.remaining
		w.remaining = 0
		return n, w.err
	}
	w.remaining -= len(p)
	return len(p), nil
}

func TestCapabilitiesPropagatesWriterErrors(t *testing.T) {
	text, _, err := executeCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	lateFailure := strings.Index(text, "      Reference:")
	if lateFailure < 0 {
		t.Fatal("report lacks evidence references")
	}
	writeErr := errors.New("capabilities output unavailable")
	for _, tc := range []struct {
		name      string
		args      []string
		remaining int
	}{
		{name: "text header"},
		{name: "text evidence", remaining: lateFailure},
		{name: "JSON", args: []string{"--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newCapabilitiesCommand()
			cmd.SetArgs(tc.args)
			cmd.SetOut(&capabilitiesFailWriter{remaining: tc.remaining, err: writeErr})
			cmd.SetErr(io.Discard)
			if err := cmd.Execute(); !errors.Is(err, writeErr) {
				t.Fatalf("error = %v, want wrapped writer error", err)
			}
		})
	}
}

func TestCapabilitiesHelpExplainsEvidenceLimits(t *testing.T) {
	output, stderr, err := executeCapabilities("--help")
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Fatalf("help wrote stderr: %q", stderr)
	}
	for _, fragment := range []string{
		"without accessing hardware",
		"simulation-tested does",
		"not mean complete",
		"Historical software-test evidence",
		"source revision",
		"does not run checks",
		"current",
		"native software-model coverage",
		"RTL simulation coverage",
		"physical-test provenance",
		"--json",
	} {
		if !strings.Contains(output, fragment) {
			t.Errorf("help missing %q", fragment)
		}
	}
}
