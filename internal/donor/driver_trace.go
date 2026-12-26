package donor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/sercanarga/pcileechgen/internal/donor/mmio"
	"github.com/sercanarga/pcileechgen/internal/donor/vfio"
	"github.com/sercanarga/pcileechgen/internal/pci"
)

// MaxDriverTraceRuns bounds how often the donor driver is restarted.
const MaxDriverTraceRuns = 10

// DriverTraceRun is one traced start of the donor's native driver.
type DriverTraceRun struct {
	Driver string
	*mmio.TargetsTrace
}

// driverTraceOps separates the hardware steps so the sequence can be tested.
type driverTraceOps struct {
	boundToVFIO func() bool
	reachable   func() (bool, error)
	startDriver func() (string, error)
	restore     func() error
	capture     func(targets []mmio.TraceTarget, action func() error) (*mmio.TargetsTrace, error)
}

// TraceDriverStart traces every memory BAR while the native driver starts,
// returning the donor to vfio-pci after each run. The donor must already be on
// vfio-pci, so a device the host is using is never taken from its driver.
// Runs completed before an error are returned with it.
func (c *Collector) TraceDriverStart(ctx context.Context, bdf pci.BDF, runs int, settle time.Duration) ([]DriverTraceRun, error) {
	dev, err := c.sysfs.ReadDeviceInfo(bdf)
	if err != nil {
		return nil, fmt.Errorf("failed to read device info for %s: %w", bdf, err)
	}
	bars, err := c.sysfs.ReadResourceFile(bdf)
	if err != nil {
		return nil, fmt.Errorf("failed to read BAR addresses for %s: %w", bdf, err)
	}
	unbind := vfio.UnbindFromVFIO
	if isNVMeClass(dev.ClassCode) {
		unbind = vfio.UnbindFromVFIOWithReset
	}
	return traceDriverStart(ctx, bdf, bars, runs, settle, driverTraceOps{
		boundToVFIO: func() bool { return vfio.IsBoundToVFIO(bdf.String()) },
		reachable:   func() (bool, error) { return vfio.ConfigSpaceReachable(bdf.String()) },
		startDriver: func() (string, error) {
			if err := unbind(bdf.String()); err != nil {
				return "", err
			}
			return vfio.WaitForNativeDriver(bdf.String(), nativeDriverBindTimeout, nativeDriverPollInterval)
		},
		restore: func() error { return c.restoreVFIO(bdf) },
		capture: mmio.CaptureTargets,
	})
}

func traceDriverStart(ctx context.Context, bdf pci.BDF, bars []pci.BAR, runs int, settle time.Duration, ops driverTraceOps) ([]DriverTraceRun, error) {
	var targets []mmio.TraceTarget
	for _, bar := range eligibleBARs(bars) {
		if bar.Address == 0 {
			slog.Warn("BAR has no assigned address; not traced", "bar", bar.Index)
			continue
		}
		targets = append(targets, mmio.TraceTarget{
			BDF: bdf.String(), BARIndex: bar.Index, BARBase: bar.Address, BARSize: int(bar.Size),
		})
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("%s has no assigned memory BARs to trace", bdf)
	}
	if !ops.boundToVFIO() {
		return nil, fmt.Errorf("%s is not bound to vfio-pci; bind the donor to vfio-pci first (a device the host is using must not be traced)", bdf)
	}

	var results []DriverTraceRun
	for run := 1; run <= runs; run++ {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		if ok, err := ops.reachable(); err != nil || !ok {
			return results, errors.Join(fmt.Errorf("%s does not respond in config space; not starting its driver", bdf), err)
		}
		slog.Info("tracing native driver start", "bdf", bdf, "run", run, "of", runs, "bars", len(targets))
		var driver string
		touched := false
		trace, err := ops.capture(targets, func() error {
			touched = true
			var startErr error
			if driver, startErr = ops.startDriver(); startErr != nil {
				return fmt.Errorf("start native driver: %w", startErr)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(settle):
				return nil
			}
		})
		if touched {
			if restoreErr := ops.restore(); restoreErr != nil {
				err = errors.Join(err, fmt.Errorf("donor was not returned to vfio-pci: %w", restoreErr))
			}
		}
		if trace != nil {
			results = append(results, DriverTraceRun{Driver: driver, TargetsTrace: trace})
		}
		if err != nil {
			return results, fmt.Errorf("driver trace run %d: %w", run, err)
		}
	}
	return results, nil
}
