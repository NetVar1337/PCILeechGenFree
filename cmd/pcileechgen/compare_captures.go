package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/sercanarga/pcileechgen/internal/captureinspect"
	"github.com/spf13/cobra"
)

func newCompareCapturesCommand() *cobra.Command {
	var before, after string
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "compare-captures",
		Short: "Compare selected saved capture metadata offline",
		Long: `Compare selected structural metadata from two saved donor captures.

Reads only the two supplied JSON files, without hardware access, driver binding,
firmware generation, or network access. Compares effective device identity,
config-space size, BAR counts, sizes and captured lengths, and recognized model ID.
Unchanged means selected structural metadata only, not raw payload byte equality,
capture completeness, or hardware compatibility.

Exit codes:
  0  Selected metadata unchanged (warnings may remain)
  1  Selected metadata different; the full report is still emitted
  2  Invalid contents, usage, input-file read, or report-output failure`,
		Example:       "  pcileechgen compare-captures --before before.json --after after.json --json",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return &captureCommandError{cause: err, code: 2}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if before == "" || after == "" {
				return &captureCommandError{cause: fmt.Errorf("--before and --after are required"), code: 2}
			}
			beforeData, err := os.ReadFile(before)
			if err != nil {
				return &captureCommandError{cause: fmt.Errorf("read before capture: %w", err), code: 2}
			}
			afterData, err := os.ReadFile(after)
			if err != nil {
				return &captureCommandError{cause: fmt.Errorf("read after capture: %w", err), code: 2}
			}
			report := captureinspect.Compare(beforeData, afterData)
			if jsonOutput {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				err = encoder.Encode(report)
			} else {
				err = renderCaptureComparisonText(cmd.OutOrStdout(), report)
			}
			if err != nil {
				return &captureCommandError{cause: fmt.Errorf("render capture comparison: %w", err), code: 2}
			}
			switch report.Status {
			case "different":
				return &captureCommandError{cause: fmt.Errorf("saved captures differ in selected structural metadata"), code: 1}
			case "invalid":
				return &captureCommandError{cause: fmt.Errorf("one or both saved captures are structurally invalid"), code: 2}
			default:
				return nil
			}
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &captureCommandError{cause: err, code: 2}
	})
	cmd.Flags().StringVar(&before, "before", "", "before saved donor capture JSON file (required)")
	cmd.Flags().StringVar(&after, "after", "", "after saved donor capture JSON file (required)")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "emit machine-readable comparison")
	return cmd
}

func renderCaptureComparisonText(out io.Writer, report captureinspect.Comparison) error {
	if _, err := fmt.Fprintf(out, "PCILeechGen saved capture comparison\nSchema version: %d\nStatus: %s\nNotice: %s\n\nBefore:\n", report.SchemaVersion, report.Status, report.Notice); err != nil {
		return err
	}
	if err := renderCaptureInspectionText(out, report.Before); err != nil {
		return err
	}
	if _, err := fmt.Fprint(out, "\nAfter:\n"); err != nil {
		return err
	}
	if err := renderCaptureInspectionText(out, report.After); err != nil {
		return err
	}
	if _, err := fmt.Fprint(out, "\nDifferences:\n"); err != nil {
		return err
	}
	if len(report.Differences) == 0 {
		_, err := fmt.Fprint(out, "  None\n")
		return err
	}
	for _, difference := range report.Differences {
		before, after := "<absent>", "<absent>"
		if difference.Before != nil {
			before = *difference.Before
		}
		if difference.After != nil {
			after = *difference.After
		}
		if _, err := fmt.Fprintf(out, "  %s: %s -> %s\n", difference.Field, before, after); err != nil {
			return err
		}
	}
	return nil
}

func init() {
	rootCmd.AddCommand(newCompareCapturesCommand())
}
