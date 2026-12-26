package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/sercanarga/pcileechgen/internal/capabilities"
	"github.com/spf13/cobra"
)

func newCapabilitiesCommand() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "capabilities",
		Short: "Report offline model capabilities and bounded verification evidence",
		Long: `Reports embedded model metadata without accessing hardware, the network, or source files.

Implementation status and verification status are separate: simulation-tested does
not mean complete. Historical software-test evidence applies only to its stated
scope and source revision. This command does not run checks or certify the current
checkout, driver compatibility, or hardware verification. Verification levels refer
to their cited scope: software-tested is native software-model coverage, while
simulation-tested is RTL simulation coverage. Hardware-verified status requires
explicit physical-test provenance; simulation and enumeration alone are not
hardware evidence.

Examples:
  pcileechgen capabilities
  pcileechgen capabilities --json`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			report := capabilities.NewReport()
			if jsonOutput {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				if err := enc.Encode(report); err != nil {
					return fmt.Errorf("render JSON capabilities report: %w", err)
				}
				return nil
			}
			return renderCapabilitiesText(cmd.OutOrStdout(), report)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "emit machine-readable report")
	return cmd
}

func renderCapabilitiesText(out io.Writer, report capabilities.Report) error {
	var writeErr error
	write := func(format string, args ...any) {
		if writeErr == nil {
			_, writeErr = fmt.Fprintf(out, format, args...)
		}
	}

	write("PCILeechGen capabilities\nSchema version: %d\nScope: %s\nNotice: %s\n",
		report.SchemaVersion, report.Scope, report.Notice)
	for _, model := range report.Models {
		write("\n%s (%s)\n", model.Name, model.ID)
		write("  Implementation status: %s\n", model.ImplementationStatus)
		write("  Verification status: %s\n", model.VerificationStatus)
		write("  Limitations:\n")
		for _, limitation := range model.Limitations {
			write("    - %s\n", limitation)
		}
		write("  Evidence/check references:\n")
		for _, evidence := range model.Evidence {
			write("    - Kind: %s\n      Reference: %s\n      Scope: %s\n",
				evidence.Kind, evidence.Reference, evidence.Scope)
			if evidence.SourceRevision != "" {
				write("      Source revision: %s\n", evidence.SourceRevision)
			}
		}
		if writeErr != nil {
			break
		}
	}
	if writeErr != nil {
		return fmt.Errorf("render capabilities report: %w", writeErr)
	}
	return nil
}

func init() {
	rootCmd.AddCommand(newCapabilitiesCommand())
}
