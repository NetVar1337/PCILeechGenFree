package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/donor"
	"github.com/sercanarga/pcileechgen/internal/pci"
)

func TestCompareCapturesProcessExitCodes(t *testing.T) {
	const helperEnvironment = "PCILEECHGEN_TEST_COMPARE_CAPTURES_MAIN"
	if os.Getenv(helperEnvironment) == "1" {
		rootCmd.SetArgs(flag.Args())
		main()
		os.Exit(0)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	inputDirectory := t.TempDir()
	writeCapture := func(name string, deviceID uint16) string {
		t.Helper()
		config := pci.NewConfigSpace()
		config.Size = pci.ConfigSpaceLegacySize
		config.WriteU32(0, uint32(deviceID)<<16|1)
		config.WriteU32(8, 0x01080200)
		capture := &donor.DeviceContext{
			Device:      pci.PCIDevice{VendorID: 1, DeviceID: deviceID, ClassCode: 0x010802},
			ConfigSpace: config,
		}
		data, err := capture.ToJSON()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(inputDirectory, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	before := writeCapture("before.json", 2)
	after := writeCapture("after.json", 3)
	invalid := filepath.Join(inputDirectory, "invalid.json")
	if err := os.WriteFile(invalid, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name        string
		args        []string
		code        int
		status      string
		beforeValid bool
		afterValid  bool
	}{
		{name: "unchanged", args: []string{"--before", before, "--after", before, "--json"}, status: "unchanged", beforeValid: true, afterValid: true},
		{name: "different", args: []string{"--before", before, "--after", after, "--json"}, code: 1, status: "different", beforeValid: true, afterValid: true},
		{name: "invalid before", args: []string{"--before", invalid, "--after", after, "--json"}, code: 2, status: "invalid", afterValid: true},
		{name: "invalid after", args: []string{"--before", before, "--after", invalid, "--json"}, code: 2, status: "invalid", beforeValid: true},
		{name: "both invalid", args: []string{"--before", invalid, "--after", invalid, "--json"}, code: 2, status: "invalid"},
		{name: "missing flag", args: []string{"--before", before}, code: 2},
		{name: "read failure", args: []string{"--before", before, "--after", filepath.Join(inputDirectory, "absent.json")}, code: 2},
		{name: "invalid flag", args: []string{"--json=invalid"}, code: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-test.run=^TestCompareCapturesProcessExitCodes$", "--", "compare-captures"}, tc.args...)
			command := exec.Command(executable, args...)
			command.Env = append(os.Environ(), helperEnvironment+"=1")
			command.Dir = t.TempDir()
			var stdout, stderr bytes.Buffer
			command.Stdout = &stdout
			command.Stderr = &stderr
			code := 0
			if err := command.Run(); err != nil {
				var exitError *exec.ExitError
				if !errors.As(err, &exitError) {
					t.Fatalf("start command: %v", err)
				}
				code = exitError.ExitCode()
			}
			if code != tc.code {
				t.Fatalf("exit %d, want %d; stdout=%s stderr=%s", code, tc.code, stdout.String(), stderr.String())
			}
			if tc.code == 0 && stderr.Len() != 0 {
				t.Fatalf("unchanged comparison wrote stderr: %s", stderr.String())
			}
			if tc.code != 0 && stderr.Len() == 0 {
				t.Fatal("nonzero outcome omitted its status message")
			}
			if tc.status == "" {
				if stdout.Len() != 0 {
					t.Fatalf("operational failure produced a report: %s", stdout.String())
				}
				return
			}
			var report struct {
				SchemaVersion int    `json:"schema_version"`
				Status        string `json:"status"`
				Before        struct {
					Valid bool `json:"valid"`
				} `json:"before"`
				After struct {
					Valid bool `json:"valid"`
				} `json:"after"`
				Differences []struct {
					Field  string  `json:"field"`
					Before *string `json:"before"`
					After  *string `json:"after"`
				} `json:"differences"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("decode report: %v; stdout=%s", err, stdout.String())
			}
			if report.SchemaVersion != 1 || report.Status != tc.status || report.Before.Valid != tc.beforeValid || report.After.Valid != tc.afterValid {
				t.Fatalf("comparison disagrees with process outcome: %+v", report)
			}
			if report.Differences == nil {
				t.Fatal("differences must be a non-null array")
			}
			if tc.status == "different" {
				if len(report.Differences) != 1 || report.Differences[0].Field != "device.device_id" {
					t.Fatalf("unexpected identity differences: %+v", report.Differences)
				}
				difference := report.Differences[0]
				if difference.Before == nil || difference.After == nil || *difference.Before != "0x0002" || *difference.After != "0x0003" {
					t.Fatalf("identity values missing or wrong: %+v", difference)
				}
			} else if len(report.Differences) != 0 {
				t.Fatalf("non-comparable or unchanged input has differences: %+v", report.Differences)
			}
		})
	}
}
