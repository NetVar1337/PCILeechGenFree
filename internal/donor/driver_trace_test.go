package donor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/donor/mmio"
	"github.com/sercanarga/pcileechgen/internal/pci"
)

type fakeDonor struct {
	steps    []string
	bound    bool
	startErr error
	restErr  error
	targets  []mmio.TraceTarget
	failRun  int
	runs     int
}

func (f *fakeDonor) ops() driverTraceOps {
	return driverTraceOps{
		boundToVFIO: func() bool { return f.bound },
		reachable:   func() (bool, error) { return true, nil },
		startDriver: func() (string, error) {
			f.steps = append(f.steps, "start")
			f.runs++
			if f.startErr != nil && f.runs >= f.failRun {
				return "", f.startErr
			}
			return "testdrv", nil
		},
		restore: func() error { f.steps = append(f.steps, "restore"); return f.restErr },
		capture: func(targets []mmio.TraceTarget, action func() error) (*mmio.TargetsTrace, error) {
			f.targets = targets
			f.steps = append(f.steps, "trace")
			if err := action(); err != nil {
				return nil, err
			}
			return &mmio.TargetsTrace{}, nil
		},
	}
}

var driverTraceBARs = []pci.BAR{
	{Index: 0, Address: 0xf0000000, Size: 0x4000, Type: pci.BARTypeMem64, Is64Bit: true},
	{Index: 1, Type: pci.BARTypeDisabled},
	{Index: 2, Address: 0xe000, Size: 0x100, Type: pci.BARTypeIO},
	{Index: 3, Address: 0, Size: 0x1000, Type: pci.BARTypeMem32},
	{Index: 4, Address: 0xf1000000, Size: 0x1000, Type: pci.BARTypeMem32},
}

func TestTraceDriverStartTracesAllMemoryBARsAndRestoresEachRun(t *testing.T) {
	f := &fakeDonor{bound: true}
	runs, err := traceDriverStart(context.Background(), pci.BDF{}, driverTraceBARs, 2, 0, f.ops())
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Driver != "testdrv" {
		t.Fatalf("runs = %+v", runs)
	}
	if got := strings.Join(f.steps, " "); got != "trace start restore trace start restore" {
		t.Errorf("steps = %q", got)
	}
	if len(f.targets) != 2 || f.targets[0].BARIndex != 0 || f.targets[1].BARIndex != 4 || f.targets[0].BARBase != 0xf0000000 {
		t.Errorf("targets = %+v", f.targets)
	}
}

func TestTraceDriverStartRefusesDeviceInUse(t *testing.T) {
	f := &fakeDonor{}
	_, err := traceDriverStart(context.Background(), pci.BDF{}, driverTraceBARs, 1, 0, f.ops())
	if err == nil || !strings.Contains(err.Error(), "not bound to vfio-pci") || len(f.steps) != 0 {
		t.Fatalf("error = %v, steps = %v", err, f.steps)
	}
}

func TestTraceDriverStartFailureStillRestoresAndKeepsEarlierRuns(t *testing.T) {
	startErr, restErr := errors.New("probe failed"), errors.New("bind failed")
	f := &fakeDonor{bound: true, startErr: startErr, failRun: 2}
	runs, err := traceDriverStart(context.Background(), pci.BDF{}, driverTraceBARs, 3, 0, f.ops())
	if !errors.Is(err, startErr) || len(runs) != 1 {
		t.Fatalf("error = %v, runs = %d", err, len(runs))
	}
	if f.steps[len(f.steps)-1] != "restore" || f.runs != 2 {
		t.Errorf("steps = %v", f.steps)
	}

	f = &fakeDonor{bound: true, restErr: restErr}
	runs, err = traceDriverStart(context.Background(), pci.BDF{}, driverTraceBARs, 3, 0, f.ops())
	if !errors.Is(err, restErr) || len(runs) != 1 || f.runs != 1 {
		t.Errorf("restore failure must stop further runs: error = %v, runs = %d", err, len(runs))
	}
}

func TestTraceDriverStartInterruptRestoresDonor(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &fakeDonor{bound: true}
	ops := f.ops()
	start := ops.startDriver
	ops.startDriver = func() (string, error) { cancel(); return start() }
	_, err := traceDriverStart(ctx, pci.BDF{}, driverTraceBARs, 2, 1<<40, ops)
	if !errors.Is(err, context.Canceled) || f.steps[len(f.steps)-1] != "restore" || f.runs != 1 {
		t.Fatalf("error = %v, steps = %v", err, f.steps)
	}
}
