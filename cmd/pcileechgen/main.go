package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "pcileechgen",
	Short: "PCILeech FPGA firmware generator",
	Long: `PCILeechGen generates custom PCILeech FPGA firmware from real donor PCI/PCIe devices.

It reads the donor device's configuration via VFIO/sysfs, generates firmware artifacts
(.coe, .sv, .tcl), and optionally builds the bitstream using Xilinx Vivado.

Hardware collection requires:
  - Linux with IOMMU/VFIO support
  - A real donor PCI/PCIe card
  - Xilinx Vivado only when performing bitstream synthesis

Offline commands such as compare-captures, inspect-capture, capabilities, boards,
and version require no hardware, administrator privileges, or Vivado.
Inspection and comparison check saved capture structure and selected metadata;
capability reports describe bounded model support and evidence. These reports
do not verify hardware compatibility.`,
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code := 1
		var codedError interface{ cliExitCode() int }
		if errors.As(err, &codedError) {
			code = codedError.cliExitCode()
		}
		os.Exit(code)
	}
}
