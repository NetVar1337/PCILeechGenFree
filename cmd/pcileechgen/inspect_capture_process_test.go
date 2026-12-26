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

func TestInspectCaptureProcessExitCodes(t *testing.T) {
	const helperEnvironment = "PCILEECHGEN_TEST_INSPECT_CAPTURE_MAIN"
	if os.Getenv(helperEnvironment) == "1" {
		rootCmd.SetArgs(flag.Args())
		main()
		os.Exit(0)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	config := pci.NewConfigSpace()
	config.Size = pci.ConfigSpaceLegacySize
	config.WriteU32(0, 0x00020001)
	config.WriteU32(8, 0x01080200)
	capture := &donor.DeviceContext{
		Device:      pci.PCIDevice{VendorID: 1, DeviceID: 2, ClassCode: 0x010802},
		ConfigSpace: config,
	}
	validData, err := capture.ToJSON()
	if err != nil {
		t.Fatal(err)
	}
	inputDirectory := t.TempDir()
	validPath := filepath.Join(inputDirectory, "valid.json")
	invalidPath := filepath.Join(inputDirectory, "invalid.json")
	for path, data := range map[string][]byte{validPath: validData, invalidPath: []byte("{")} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name   string
		args   []string
		code   int
		report bool
	}{
		{name: "valid capture", args: []string{"inspect-capture", "--input", validPath, "--json"}, report: true},
		{name: "invalid capture", args: []string{"inspect-capture", "--input", invalidPath, "--json"}, code: 1, report: true},
		{name: "read failure", args: []string{"inspect-capture", "--input", filepath.Join(inputDirectory, "absent.json"), "--json"}, code: 2},
		{name: "missing input", args: []string{"inspect-capture"}, code: 2},
		{name: "usage failure", args: []string{"inspect-capture", "--json=invalid"}, code: 2},
		{name: "legacy error unchanged", args: []string{"capabilities", "--json=invalid"}, code: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-test.run=^TestInspectCaptureProcessExitCodes$", "--"}, tc.args...)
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
				t.Fatalf("successful inspection wrote stderr: %s", stderr.String())
			}
			if tc.code != 0 && stderr.Len() == 0 {
				t.Fatal("failure omitted its error message")
			}
			if !tc.report {
				if stdout.Len() != 0 {
					t.Fatalf("operational failure produced a report: %s", stdout.String())
				}
				return
			}
			var report struct {
				SchemaVersion int  `json:"schema_version"`
				Valid         bool `json:"valid"`
				Diagnostics   []struct {
					Code string `json:"code"`
				} `json:"diagnostics"`
				Model *struct {
					ID string `json:"id"`
				} `json:"model"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("decode report: %v; stdout=%s", err, stdout.String())
			}
			if report.SchemaVersion != 1 || report.Valid != (tc.code == 0) {
				t.Fatalf("report disagrees with process outcome: %+v", report)
			}
			if report.Valid {
				if report.Model == nil || report.Model.ID != "nvme" {
					t.Fatalf("valid capture missing its class match: %+v", report)
				}
			} else if len(report.Diagnostics) == 0 || report.Diagnostics[0].Code != "invalid_json" {
				t.Fatalf("malformed capture missing its JSON diagnosis: %+v", report)
			}
		})
	}
}
