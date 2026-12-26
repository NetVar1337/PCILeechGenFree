package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/sercanarga/pcileechgen/internal/color"
	"github.com/sercanarga/pcileechgen/internal/donor"
	"github.com/sercanarga/pcileechgen/internal/donor/behavior"
	"github.com/sercanarga/pcileechgen/internal/donor/mmio"
	"github.com/sercanarga/pcileechgen/internal/pci"
	"github.com/spf13/cobra"
)

func runDriverStartTrace(cmd *cobra.Command, opts mmioTraceOptions) error {
	for _, name := range []string{"bar-index", "bar-size", "bar-base", "class-code", "output", "rules-output", "trace-file", "json"} {
		if cmd.Flags().Changed(name) {
			return fmt.Errorf("--%s cannot be used with --driver-start", name)
		}
	}
	bdf, err := pci.ParseBDF(opts.bdf)
	if err != nil {
		return fmt.Errorf("invalid BDF %q: %w", opts.bdf, err)
	}
	if opts.repeat < 1 || opts.repeat > donor.MaxDriverTraceRuns {
		return fmt.Errorf("--repeat must be between 1 and %d", donor.MaxDriverTraceRuns)
	}
	if opts.duration <= 0 {
		return fmt.Errorf("--duration must be greater than zero")
	}
	// Settle output problems before touching the donor.
	if err := prepareTraceDir(opts.outputDir); err != nil {
		return err
	}

	// Ctrl+C must still stop tracing and return the donor to vfio-pci.
	ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	runs, traceErr := donor.NewCollector().TraceDriverStart(ctx, bdf, opts.repeat, opts.duration)
	if errors.Is(traceErr, context.Canceled) {
		fmt.Fprintln(cmd.ErrOrStderr(), color.Warn("interrupted; keeping completed runs"))
	}
	return errors.Join(traceErr, saveDriverTraces(cmd.OutOrStdout(), opts.outputDir, runs))
}

func prepareTraceDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create trace directory: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read trace directory: %w", err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("trace directory %q is not empty; choose a new --output-dir", dir)
	}
	return nil
}

// saveDriverTraces writes every trace, then infers rules per BAR from the runs
// without known gaps: a missing event could turn into a wrong rule.
func saveDriverTraces(out io.Writer, dir string, runs []donor.DriverTraceRun) error {
	complete := make(map[int][]*mmio.TraceResult)
	var bars []int
	for i, run := range runs {
		fmt.Fprintln(out, color.Header(fmt.Sprintf("Run %d: driver %s", i+1, run.Driver)))
		if !run.Complete() {
			fmt.Fprintln(out, color.Warn(fmt.Sprintf("incomplete trace: %d events lost, %d undecoded, truncated=%v; not used for rules",
				run.Lost, run.Undecoded, run.Truncated)))
		}
		for _, trace := range run.Traces {
			pattern := mmio.Analyze(trace)
			fmt.Fprintf(out, "BAR%d: %d reads, %d writes\n", trace.BARIndex, pattern.TotalReads, pattern.TotalWrites)
			data, err := json.MarshalIndent(trace, "", "  ")
			if err != nil {
				return fmt.Errorf("marshal BAR%d trace: %w", trace.BARIndex, err)
			}
			path := filepath.Join(dir, fmt.Sprintf("bar%d-run%d.json", trace.BARIndex, i+1))
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return fmt.Errorf("write trace: %w", err)
			}
			if !run.Complete() || len(trace.Records) == 0 {
				continue
			}
			if len(complete[trace.BARIndex]) == 0 {
				bars = append(bars, trace.BARIndex)
			}
			complete[trace.BARIndex] = append(complete[trace.BARIndex], trace)
		}
	}
	for _, bar := range bars {
		rules, err := behavior.Infer(complete[bar]...)
		if err != nil {
			fmt.Fprintln(out, color.Warn(fmt.Sprintf("BAR%d: no rules inferred: %v", bar, err)))
			continue
		}
		if len(rules.Rules) == 0 {
			fmt.Fprintf(out, "BAR%d: no repeated write-triggered behavior found\n", bar)
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("bar%d-rules.json", bar))
		if err := behavior.SaveRuleSet(rules, path); err != nil {
			return err
		}
		fmt.Fprintln(out, color.OK(fmt.Sprintf("BAR%d: saved %d rules to %s", bar, len(rules.Rules), path)))
	}
	return nil
}
