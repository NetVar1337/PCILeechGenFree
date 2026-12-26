package mmio

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	// mmiotrace runs with only the boot CPU online, so one per-CPU buffer matters.
	bootCPUBufferPath = tracingDir + "/per_cpu/cpu0/buffer_size_kb"
	traceBufferKB     = 16384
	maxTargetRecords  = 2_000_000

	drainPoll    = 100 * time.Millisecond
	drainQuiet   = 3 // polls without a new line before the pipe counts as empty
	drainTimeout = 10 * time.Second
)

// TargetsTrace holds one trace per target, all on the same time base.
type TargetsTrace struct {
	Traces []*TraceResult

	Lost      uint64 // events the kernel dropped
	Undecoded int    // accesses the kernel or parser could not decode
	Truncated bool   // record limit reached
}

// Complete reports whether no relevant event is known to be missing.
func (t *TargetsTrace) Complete() bool {
	return t.Lost == 0 && t.Undecoded == 0 && !t.Truncated
}

func newTargetsTrace(targets []TraceTarget) (*TargetsTrace, error) {
	if len(targets) == 0 {
		return nil, fmt.Errorf("no memory BARs to trace")
	}
	out := &TargetsTrace{}
	for _, target := range targets {
		if err := validateTraceTarget(target); err != nil {
			return nil, err
		}
		out.Traces = append(out.Traces, &TraceResult{
			SchemaVersion: TraceSchemaVersion, BDF: target.BDF,
			BARIndex: target.BARIndex, BARBase: target.BARBase, BARSize: target.BARSize,
		})
	}
	return out, nil
}

// lostEvents parses the kernel's "MARK 0.000000 Lost N events." line.
func lostEvents(line string) uint64 {
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "MARK" || fields[2] != "Lost" {
		return 0
	}
	count, err := strconv.ParseUint(fields[3], 10, 64)
	if err != nil {
		return 0
	}
	return count
}

// collect sorts trace lines into the targets until the reader ends.
func (t *TargetsTrace) collect(reader io.Reader, targets []TraceTarget, lines *atomic.Uint64) error {
	scanner := bufio.NewScanner(reader)
	var first time.Duration
	total := 0
	for scanner.Scan() {
		lines.Add(1)
		line := scanner.Text()
		if lost := lostEvents(line); lost > 0 {
			t.Lost += lost
			continue
		}
		if strings.HasPrefix(line, "UNKNOWN ") {
			t.Undecoded++
			continue
		}
		rec, isMMIO, err := parseRawMMIOTraceLine(line)
		if !isMMIO {
			continue
		}
		if err != nil {
			t.Undecoded++
			continue
		}
		for i, target := range targets {
			if rec.Address < target.BARBase || rec.Address-target.BARBase >= uint64(target.BARSize) {
				continue
			}
			if applyTraceTarget(&rec, target) != nil {
				t.Undecoded++
				break
			}
			if total == maxTargetRecords {
				t.Truncated = true
				break
			}
			if total == 0 {
				first = rec.Timestamp
			}
			total++
			rec.Timestamp -= first
			t.Traces[i].Records = append(t.Traces[i].Records, rec)
			break
		}
	}
	return scanner.Err()
}

// pipeReader retries empty non-blocking reads until it is stopped.
type pipeReader struct {
	source io.Reader
	stop   <-chan struct{}
}

func (r pipeReader) Read(buf []byte) (int, error) {
	for {
		n, err := r.source.Read(buf)
		if n > 0 {
			return n, nil
		}
		select {
		case <-r.stop:
			return 0, io.EOF
		default:
		}
		if err != nil && !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, io.EOF) {
			return 0, err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// captureFrom collects targets from pipe while action runs. quiesce stops event
// production; whatever is still buffered is then drained before pipe is closed.
func captureFrom(pipe io.ReadCloser, targets []TraceTarget, action func() error, quiesce func()) (*TargetsTrace, error) {
	result, err := newTargetsTrace(targets)
	if err != nil {
		_ = pipe.Close()
		return nil, err
	}
	startedAt := time.Now()
	stop := make(chan struct{})
	done := make(chan error, 1)
	var lines atomic.Uint64
	go func() { done <- result.collect(pipeReader{pipe, stop}, targets, &lines) }()

	actionErr := action()
	elapsed := time.Since(startedAt)
	quiesce()

	deadline := time.Now().Add(drainTimeout)
	drained := false
	for quiet, seen := 0, lines.Load(); time.Now().Before(deadline); {
		time.Sleep(drainPoll)
		if now := lines.Load(); now != seen {
			quiet, seen = 0, now
		} else if quiet++; quiet == drainQuiet {
			drained = true
			break
		}
	}
	close(stop)
	_ = pipe.Close()
	select {
	case err = <-done:
	case <-time.After(drainTimeout):
		return nil, errors.Join(actionErr, fmt.Errorf("trace reader did not stop"))
	}
	if errors.Is(err, os.ErrClosed) {
		err = nil
	}
	if actionErr != nil {
		return nil, actionErr
	}
	if err != nil {
		return nil, fmt.Errorf("read trace pipe: %w", err)
	}
	if !drained {
		result.Truncated = true
	}
	for _, trace := range result.Traces {
		trace.StartTime = startedAt
		trace.Duration = elapsed
	}
	return result, nil
}

// CaptureTargets traces every target while action runs. mmiotrace only sees
// mappings created after it is enabled, so action must start the driver.
func CaptureTargets(targets []TraceTarget, action func() error) (*TargetsTrace, error) {
	if _, err := newTargetsTrace(targets); err != nil {
		return nil, err
	}
	defer growTraceBuffer()()
	disable, err := enableMMIOTrace()
	if err != nil {
		return nil, err
	}
	defer disable()

	pipe, err := os.OpenFile(tracePipe, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("cannot open trace_pipe: %w", err)
	}
	return captureFrom(pipe, targets, action, stopTracing)
}

// growTraceBuffer enlarges the boot CPU's buffer so driver init does not overrun
// it, and returns a function that restores the old size.
func growTraceBuffer() func() {
	previous, err := os.ReadFile(bootCPUBufferPath)
	size := parseBufferKB(string(previous))
	if err != nil || size == 0 || size >= traceBufferKB {
		return func() {}
	}
	write := func(kb int) {
		if err := os.WriteFile(bootCPUBufferPath, []byte(strconv.Itoa(kb)), 0644); err != nil {
			slog.Warn("cannot resize trace buffer", "kb", kb, "error", err)
		}
	}
	write(traceBufferKB)
	return func() { write(size) }
}

// parseBufferKB reads "1408" or "7 (expanded: 1408)"; 0 means unknown.
func parseBufferKB(raw string) int {
	if _, expanded, ok := strings.Cut(raw, "expanded:"); ok {
		raw = strings.TrimRight(strings.TrimSpace(expanded), ")")
	}
	size, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return size
}
