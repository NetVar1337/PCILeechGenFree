package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/sercanarga/pcileechgen/internal/captureinspect"
	"github.com/spf13/cobra"
)

type captureInspectionError struct {
	cause error
	code  int
}

func (e *captureInspectionError) Error() string    { return e.cause.Error() }
func (e *captureInspectionError) Unwrap() error    { return e.cause }
func (e *captureInspectionError) cliExitCode() int { return e.code }

func newInspectCaptureCommand() *cobra.Command {
	var input string
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "inspect-capture",
		Short: "Inspect a saved donor capture offline without accessing hardware",
		Long: `Inspect saved capture structure and report the recognized model's limitations.

Reads only the supplied JSON file. This command does not collect hardware data,
bind drivers, generate firmware, or establish hardware or driver readiness.
Model evidence is historical, not verification of the current device or checkout.

Exit codes:
  0  Structurally valid capture (warnings may remain)
  1  Invalid capture contents; the requested report is still emitted
  2  Usage, input-file read, or report-output failure`,
		Example:       "  pcileechgen inspect-capture --input device_context.json\n  pcileechgen inspect-capture --input device_context.json --json",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return &captureInspectionError{cause: err, code: 2}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if input == "" {
				return &captureInspectionError{cause: fmt.Errorf("--input is required"), code: 2}
			}
			data, err := os.ReadFile(input)
			if err != nil {
				return &captureInspectionError{cause: fmt.Errorf("read capture: %w", err), code: 2}
			}
			report := captureinspect.Inspect(data)
			if jsonOutput {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				err = encoder.Encode(report)
			} else {
				err = renderCaptureInspectionText(cmd.OutOrStdout(), report)
			}
			if err != nil {
				return &captureInspectionError{cause: fmt.Errorf("render capture inspection: %w", err), code: 2}
			}
			if !report.Valid {
				return &captureInspectionError{cause: fmt.Errorf("saved capture is structurally invalid"), code: 1}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &captureInspectionError{cause: err, code: 2}
	})
	cmd.Flags().StringVar(&input, "input", "", "saved donor capture JSON file (required)")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "emit machine-readable report")
	return cmd
}

func renderCaptureInspectionText(out io.Writer, report captureinspect.Report) error {
	var writeErr error
	write := func(format string, args ...any) {
		if writeErr == nil {
			_, writeErr = fmt.Fprintf(out, format, args...)
		}
	}
	write("PCILeechGen saved capture inspection\nSchema version: %d\nValid: %t\nNotice: %s\n", report.SchemaVersion, report.Valid, report.Notice)
	if device := report.Device; device != nil {
		write("\nDevice:\n  Vendor ID: 0x%04x\n  Device ID: 0x%04x\n  Class code: 0x%06x\n  Config space size: %d\n  BAR count: %d\n", device.VendorID, device.DeviceID, device.ClassCode, device.ConfigSpaceSize, device.BARCount)
	}
	if model := report.Model; model != nil {
		write("\nModel: %s (%s)\n", model.Name, model.ID)
		write("  Implementation status: %s\n  Verification status: %s\n", model.ImplementationStatus, model.VerificationStatus)
		write("  Limitations:\n")
		for _, limitation := range model.Limitations {
			write("    - %s\n", limitation)
		}
		write("  Evidence/check references:\n")
		for _, evidence := range model.Evidence {
			write("    - Kind: %s\n      Reference: %s\n      Scope: %s\n", evidence.Kind, evidence.Reference, evidence.Scope)
			if evidence.SourceRevision != "" {
				write("      Source revision: %s\n", evidence.SourceRevision)
			}
		}
	}
	write("\nDiagnostics:\n")
	if len(report.Diagnostics) == 0 {
		write("  None\n")
	}
	for _, diagnostic := range report.Diagnostics {
		write("  - Severity: %s\n    Code: %s\n    Field: %s\n    Message: %s\n", diagnostic.Severity, diagnostic.Code, diagnostic.Field, diagnostic.Message)
	}
	return writeErr
}

func init() {
	rootCmd.AddCommand(newInspectCaptureCommand())
}
