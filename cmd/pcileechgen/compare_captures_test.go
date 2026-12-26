package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/captureinspect"
)

func runCompareCaptures(args ...string) (string, error) {
	cmd := newCompareCapturesCommand()
	var out, stderr bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func decodeCaptureComparison(t *testing.T, output string) captureinspect.Comparison {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	var report captureinspect.Comparison
	if err := decoder.Decode(&report); err != nil {
		t.Fatal(err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("expected one JSON object: %v", err)
	}
	return report
}

func compareCaptureValidData(t *testing.T) []byte {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal(inspectCaptureValidData(t), &data); err != nil {
		t.Fatal(err)
	}
	data["bars"] = []map[string]any{{"index": 0, "size": 4}, {"index": 1, "size": 4}}
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func comparisonChangedData(t *testing.T) []byte {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal(compareCaptureValidData(t), &data); err != nil {
		t.Fatal(err)
	}
	data["bar_contents"] = map[string]string{"1": ""}
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestCompareCapturesReportsAndFormats(t *testing.T) {
	valid := compareCaptureValidData(t)
	changed := comparisonChangedData(t)
	for _, test := range []struct {
		name          string
		before, after []byte
		status        string
		code          int
	}{
		{"unchanged with partial BAR warning", valid, valid, "unchanged", 0},
		{"different", valid, changed, "different", 1},
		{"invalid before", []byte("{"), valid, "invalid", 2},
		{"invalid after", valid, []byte("{}"), "invalid", 2},
		{"both invalid", []byte("{"), []byte("{}"), "invalid", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := inspectCaptureFile(t, test.before)
			after := inspectCaptureFile(t, test.after)
			args := []string{"--before", before, "--after", after}
			output, err := runCompareCaptures(append(args, "--json")...)
			if inspectCaptureExitCode(err) != test.code {
				t.Fatalf("exit: %v", err)
			}
			report := decodeCaptureComparison(t, output)
			if report.Status != test.status || !reflect.DeepEqual(report.Before, captureinspect.Inspect(test.before)) || !reflect.DeepEqual(report.After, captureinspect.Inspect(test.after)) {
				t.Fatalf("incomplete comparison: %+v", report)
			}
			if report.Differences == nil || (test.status == "invalid" && len(report.Differences) != 0) {
				t.Fatalf("unexpected differences: %+v", report.Differences)
			}
			if test.status == "unchanged" {
				partialWarning := false
				for _, diagnostic := range report.Before.Diagnostics {
					if diagnostic.Severity == "warning" && diagnostic.Code == "partial_bar_contents" {
						partialWarning = true
					}
				}
				if !partialWarning {
					t.Fatal("missing partial BAR warning")
				}
			}
			text, textErr := runCompareCaptures(args...)
			if inspectCaptureExitCode(textErr) != test.code {
				t.Fatalf("text exit: %v", textErr)
			}
			var beforeText, afterText bytes.Buffer
			if renderErr := renderCaptureInspectionText(&beforeText, report.Before); renderErr != nil {
				t.Fatal(renderErr)
			}
			if renderErr := renderCaptureInspectionText(&afterText, report.After); renderErr != nil {
				t.Fatal(renderErr)
			}
			for _, want := range []string{fmt.Sprintf("Schema version: %d", report.SchemaVersion), "Status: " + report.Status, report.Notice, "Before:\n" + beforeText.String(), "After:\n" + afterText.String()} {
				if !strings.Contains(text, want) {
					t.Errorf("text missing %q", want)
				}
			}
			for _, difference := range report.Differences {
				beforeValue, afterValue := "<absent>", "<absent>"
				if difference.Before != nil {
					beforeValue = *difference.Before
				}
				if difference.After != nil {
					afterValue = *difference.After
				}
				if !strings.Contains(text, difference.Field+": "+beforeValue+" -> "+afterValue) {
					t.Errorf("missing text difference: %+v", difference)
				}
			}
			again, againErr := runCompareCaptures(append(args, "--json")...)
			if again != output || inspectCaptureExitCode(againErr) != test.code {
				t.Fatal("non-deterministic comparison")
			}
		})
	}
}

func TestCompareCapturesJSONValues(t *testing.T) {
	before := inspectCaptureFile(t, compareCaptureValidData(t))
	after := inspectCaptureFile(t, comparisonChangedData(t))
	output, err := runCompareCaptures("--before", before, "--after", after, "--json")
	if inspectCaptureExitCode(err) != 1 {
		t.Fatal(err)
	}
	var report struct {
		Differences []map[string]any `json:"differences"`
	}
	if decodeErr := json.Unmarshal([]byte(output), &report); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	want := []map[string]any{
		{"field": "bars[0].captured_length", "before": "1", "after": nil},
		{"field": "bars[1].captured_length", "before": nil, "after": "0"},
	}
	if !reflect.DeepEqual(report.Differences, want) {
		t.Fatalf("string/null difference contract: %#v", report.Differences)
	}
}

func TestCompareCapturesUsageAndReadFailures(t *testing.T) {
	valid := inspectCaptureFile(t, compareCaptureValidData(t))
	missing := filepath.Join(t.TempDir(), "missing.json")
	for _, args := range [][]string{
		nil, {"--before", valid}, {"--after", valid},
		{"--before", "", "--after", valid},
		{"--unknown"}, {"--json=invalid"}, {"--before"},
		{"--before", valid, "--after", valid, "unexpected"},
		{"--before", missing, "--after", valid},
		{"--before", valid, "--after", missing},
	} {
		output, err := runCompareCaptures(args...)
		if output != "" || inspectCaptureExitCode(err) != 2 {
			t.Fatalf("args %q: output %q, error %v", args, output, err)
		}
	}
	for _, args := range [][]string{{"--before", missing, "--after", valid}, {"--before", valid, "--after", missing}} {
		_, err := runCompareCaptures(args...)
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("lost read cause: %v", err)
		}
	}
	output, err := runCompareCaptures("--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"selected structural metadata", "raw payload byte equality", "0  ", "1  ", "2  "} {
		if !strings.Contains(output, want) {
			t.Errorf("help missing %q", want)
		}
	}
	output, err = runCompareCaptures()
	if output != "" || inspectCaptureExitCode(err) != 2 {
		t.Fatalf("factory leaked flags: %q, %v", output, err)
	}
}

func TestCompareCapturesWriterFailures(t *testing.T) {
	valid := inspectCaptureFile(t, compareCaptureValidData(t))
	failure := errors.New("comparison writer failed")
	for _, format := range [][]string{nil, {"--json"}} {
		cmd := newCompareCapturesCommand()
		cmd.SetOut(inspectCaptureBrokenWriter{err: failure})
		cmd.SetErr(io.Discard)
		cmd.SetArgs(append([]string{"--before", valid, "--after", valid}, format...))
		err := cmd.Execute()
		if inspectCaptureExitCode(err) != 2 || !errors.Is(err, failure) {
			t.Fatalf("lost output error: %v", err)
		}
	}
}
