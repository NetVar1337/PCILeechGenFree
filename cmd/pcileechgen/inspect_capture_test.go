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

func runInspectCapture(args ...string) (string, error) {
	cmd := newInspectCaptureCommand()
	var out, stderr bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func inspectCaptureExitCode(err error) int {
	if err == nil {
		return 0
	}
	var coded interface{ cliExitCode() int }
	if errors.As(err, &coded) {
		return coded.cliExitCode()
	}
	return -1
}

func inspectCaptureFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "capture.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func inspectCaptureValidData(t *testing.T) []byte {
	t.Helper()
	words := make([]string, 64)
	for i := range words {
		words[i] = "00000000"
	}
	data, err := json.Marshal(map[string]any{
		"device":            map[string]any{"vendor_id": 32902, "device_id": 4660, "class_code": 67586},
		"config_space_size": 256, "config_space_hex": words,
		"bars":         []map[string]any{{"index": 0, "size": 4}},
		"bar_contents": map[string]string{"0": "AA=="},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decodeInspectCapture(t *testing.T, output string) captureinspect.Report {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(output))
	dec.DisallowUnknownFields()
	var report captureinspect.Report
	if err := dec.Decode(&report); err != nil {
		t.Fatal(err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("trailing output: %v", err)
	}
	return report
}

func TestInspectCaptureMalformedReports(t *testing.T) {
	valid := inspectCaptureValidData(t)
	var short map[string]any
	if err := json.Unmarshal(valid, &short); err != nil {
		t.Fatal(err)
	}
	short["config_space_hex"] = []string{"00000000"}
	shortData, err := json.Marshal(short)
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{[]byte("{"), []byte("{}"), shortData} {
		path := inspectCaptureFile(t, data)
		for _, format := range [][]string{{}, {"--json"}} {
			args := append([]string{"--input", path}, format...)
			output, err := runInspectCapture(args...)
			if inspectCaptureExitCode(err) != 1 {
				t.Fatalf("invalid capture exit: %v", err)
			}
			if len(format) != 0 {
				report := decodeInspectCapture(t, output)
				if report.Valid || len(report.Diagnostics) == 0 {
					t.Fatalf("missing invalid diagnosis: %+v", report)
				}
				if string(data) == "{" && report.Diagnostics[0].Code != "invalid_json" {
					t.Fatalf("wrong JSON diagnosis: %+v", report.Diagnostics)
				}
			} else if !strings.Contains(output, "Valid: false") {
				t.Fatalf("missing invalid text report: %s", output)
			}
		}
	}
}

func TestInspectCaptureFormatsAndRepeatability(t *testing.T) {
	data := inspectCaptureValidData(t)
	path := inspectCaptureFile(t, data)
	output, err := runInspectCapture("--input", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	actual := decodeInspectCapture(t, output)
	expected := captureinspect.Inspect(data)
	if !actual.Valid || !reflect.DeepEqual(actual, expected) {
		t.Fatalf("report differs: %+v / %+v", actual, expected)
	}
	warning := false
	for _, diagnostic := range actual.Diagnostics {
		warning = warning || diagnostic.Severity == "warning"
	}
	if !warning {
		t.Fatal("partial BAR capture must preserve warning")
	}
	text, err := runInspectCapture("--input", path)
	if err != nil {
		t.Fatal(err)
	}
	contains := func(s string) {
		t.Helper()
		if !strings.Contains(text, s) {
			t.Errorf("text missing %q: %s", s, text)
		}
	}
	contains(fmt.Sprintf("Schema version: %d", actual.SchemaVersion))
	contains("Valid: true")
	contains(actual.Notice)
	if actual.Device == nil || actual.Model == nil {
		t.Fatalf("missing device/model: %+v", actual)
	}
	contains(fmt.Sprintf("Vendor ID: 0x%04x", actual.Device.VendorID))
	contains(fmt.Sprintf("Device ID: 0x%04x", actual.Device.DeviceID))
	contains(fmt.Sprintf("Class code: 0x%06x", actual.Device.ClassCode))
	contains(fmt.Sprintf("Config space size: %d", actual.Device.ConfigSpaceSize))
	contains(fmt.Sprintf("BAR count: %d", actual.Device.BARCount))
	contains(actual.Model.Name + " (" + actual.Model.ID + ")")
	contains("Implementation status: " + actual.Model.ImplementationStatus)
	contains("Verification status: " + actual.Model.VerificationStatus)
	for _, s := range actual.Model.Limitations {
		contains(s)
	}
	for _, e := range actual.Model.Evidence {
		contains(e.Kind)
		contains(e.Reference)
		contains(e.Scope)
		if e.SourceRevision != "" {
			contains(e.SourceRevision)
		}
	}
	for _, d := range actual.Diagnostics {
		contains(d.Severity)
		contains(d.Code)
		contains(d.Field)
		contains(d.Message)
	}
	again, err := runInspectCapture("--input", path, "--json")
	if err != nil || again != output {
		t.Fatalf("non-repeatable report: %v", err)
	}
	empty, err := runInspectCapture()
	if empty != "" || inspectCaptureExitCode(err) != 2 {
		t.Fatalf("flag state leaked: %q, %v", empty, err)
	}
}

func TestInspectCaptureUsageAndReadErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.json")
	for _, args := range [][]string{nil, {"--input", ""}, {"--input", missing}, {"--unknown"}, {"--json=bad"}, {"--input"}, {"positional"}, {"--bdf", "00:00.0"}} {
		out, err := runInspectCapture(args...)
		if out != "" || inspectCaptureExitCode(err) != 2 {
			t.Errorf("args %q: output %q, error %v", args, out, err)
		}
	}
	_, err := runInspectCapture("--input", missing)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read cause lost: %v", err)
	}
	out, err := runInspectCapture("--help")
	if err != nil || !strings.Contains(out, "--input") {
		t.Fatalf("help: %q, %v", out, err)
	}
}

type inspectCaptureBrokenWriter struct{ err error }

func (w inspectCaptureBrokenWriter) Write([]byte) (int, error) { return 0, w.err }

func TestInspectCaptureOutputErrors(t *testing.T) {
	path := inspectCaptureFile(t, inspectCaptureValidData(t))
	failure := errors.New("output unavailable")
	for _, format := range [][]string{{}, {"--json"}} {
		cmd := newInspectCaptureCommand()
		cmd.SetOut(inspectCaptureBrokenWriter{failure})
		cmd.SetErr(io.Discard)
		cmd.SetArgs(append([]string{"--input", path}, format...))
		err := cmd.Execute()
		if inspectCaptureExitCode(err) != 2 || !errors.Is(err, failure) {
			t.Fatalf("output error lost: %v", err)
		}
	}
}
