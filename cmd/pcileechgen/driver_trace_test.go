package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sercanarga/pcileechgen/internal/donor"
	"github.com/sercanarga/pcileechgen/internal/donor/behavior"
	"github.com/sercanarga/pcileechgen/internal/donor/mmio"
)

// A write to 0x14 makes the status register at 0x1C change.
func resetSequence() *mmio.TraceResult {
	const bdf, base = "0000:03:00.0", 0xf0000000
	rec := func(kind mmio.AccessType, offset uint32, value uint64, at time.Duration) mmio.AccessRecord {
		return mmio.AccessRecord{BDF: bdf, Address: base + uint64(offset), Offset: offset, Width: 4, Type: kind, Value: value, Timestamp: at}
	}
	return &mmio.TraceResult{
		SchemaVersion: mmio.TraceSchemaVersion, BDF: bdf, BARBase: base, BARSize: 0x1000,
		Records: []mmio.AccessRecord{
			rec(mmio.AccessWrite, 0x14, 1, 0),
			rec(mmio.AccessRead, 0x1C, 0, time.Microsecond),
			rec(mmio.AccessRead, 0x1C, 1, 2*time.Microsecond),
		},
	}
}

func TestSaveDriverTracesInfersRulesFromCompleteRunsOnly(t *testing.T) {
	run := func(lost uint64) donor.DriverTraceRun {
		return donor.DriverTraceRun{Driver: "testdrv", TargetsTrace: &mmio.TargetsTrace{
			Traces: []*mmio.TraceResult{resetSequence()}, Lost: lost,
		}}
	}
	for _, tc := range []struct {
		name      string
		runs      []donor.DriverTraceRun
		wantRules bool
	}{
		{"two complete runs", []donor.DriverTraceRun{run(0), run(0)}, true},
		{"one run is incomplete", []donor.DriverTraceRun{run(0), run(3)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var out bytes.Buffer
			if err := saveDriverTraces(&out, dir, tc.runs); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"bar0-run1.json", "bar0-run2.json"} {
				file, err := os.Open(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				trace, err := mmio.ParseJSONTrace(file)
				_ = file.Close()
				if err != nil || len(trace.Records) != 3 {
					t.Fatalf("%s: %v", name, err)
				}
			}
			rules, err := behavior.LoadRuleSet(filepath.Join(dir, "bar0-rules.json"))
			if (err == nil) != tc.wantRules {
				t.Fatalf("rules error = %v, want rules = %v\n%s", err, tc.wantRules, out.String())
			}
			if tc.wantRules && len(rules.Rules) != 1 {
				t.Errorf("rules = %+v", rules.Rules)
			}
			if !tc.wantRules && !strings.Contains(out.String(), "incomplete trace") {
				t.Errorf("missing warning:\n%s", out.String())
			}
		})
	}
}

func TestPrepareTraceDirRefusesExistingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := prepareTraceDir(filepath.Join(dir, "new")); err != nil {
		t.Fatal(err)
	}
	if err := prepareTraceDir(dir); err == nil {
		t.Fatal("non-empty directory accepted")
	}
}
