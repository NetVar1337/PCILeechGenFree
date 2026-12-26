package mmio

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeTracePipe behaves like a non-blocking trace_pipe: EAGAIN when empty.
type fakeTracePipe struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	closed bool
}

func (p *fakeTracePipe) Write(data string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.buf.WriteString(data)
}

func (p *fakeTracePipe) Read(out []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.buf.Len() == 0 {
		return 0, syscall.EAGAIN
	}
	return p.buf.Read(out)
}

func (p *fakeTracePipe) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	return nil
}

var testTargets = []TraceTarget{
	{BDF: "0000:03:00.0", BARIndex: 0, BARBase: 0xf0000000, BARSize: 0x1000},
	{BDF: "0000:03:00.0", BARIndex: 2, BARBase: 0xf1000000, BARSize: 0x100},
}

func TestCaptureFromSortsRecordsByBARAndDrainsAfterAction(t *testing.T) {
	pipe := &fakeTracePipe{}
	got, err := captureFrom(pipe, testTargets, func() error {
		pipe.Write("VERSION 20070824\nMAP 1.0 1 0xf0000000 0xffff 0x1000 0x0 0\n" +
			"W 4 10.000000 1 0xf0000014 0x460001 0x0 0\n" +
			"R 4 10.500000 2 0xf1000010 0x7 0x0 0\n" +
			"R 4 10.600000 3 0xe0000000 0x9 0x0 0\n") // another device
		return nil
	}, func() {
		pipe.Write("R 4 11.000000 1 0xf000001c 0x1 0x0 0\n") // still buffered when tracing stops
	})
	if err != nil {
		t.Fatal(err)
	}
	if !pipe.closed || !got.Complete() {
		t.Fatalf("closed = %v, result = %+v", pipe.closed, got)
	}
	bar0, bar2 := got.Traces[0], got.Traces[1]
	if len(bar0.Records) != 2 || len(bar2.Records) != 1 {
		t.Fatalf("records: BAR0=%d BAR2=%d", len(bar0.Records), len(bar2.Records))
	}
	if bar0.Records[1].Offset != 0x1c || bar0.Records[1].Timestamp != time.Second {
		t.Errorf("drained record = %+v", bar0.Records[1])
	}
	if bar2.Records[0].BARIndex != 2 || bar2.Records[0].Timestamp != 500*time.Millisecond {
		t.Errorf("BAR2 must share the time base: %+v", bar2.Records[0])
	}
	for _, trace := range got.Traces {
		if _, err := trace.MarshalJSON(); err != nil {
			t.Errorf("BAR%d is not serializable: %v", trace.BARIndex, err)
		}
	}
}

func TestCaptureFromReportsActionError(t *testing.T) {
	want := errors.New("probe failed")
	pipe := &fakeTracePipe{}
	quiesced := false
	_, err := captureFrom(pipe, testTargets, func() error { return want }, func() { quiesced = true })
	if !errors.Is(err, want) || !quiesced || !pipe.closed {
		t.Fatalf("error = %v, quiesced = %v, closed = %v", err, quiesced, pipe.closed)
	}
}

func TestTargetsTraceCountsMissingEvents(t *testing.T) {
	pipe := &fakeTracePipe{}
	got, err := captureFrom(pipe, testTargets, func() error {
		pipe.Write("MARK 0.000000 Lost 12 events.\nMARK 1.0 user note\n" +
			"UNKNOWN 1.0 1 0xf0000000 8b,00,00 0x0 0\nR 4 1.0 1 0xf0000002 0x1 0x0 0\n")
		return nil
	}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if got.Lost != 12 || got.Undecoded != 2 || got.Complete() {
		t.Fatalf("lost = %d, undecoded = %d", got.Lost, got.Undecoded)
	}
}

func TestPipeReaderReturnsRealErrors(t *testing.T) {
	want := errors.New("broken")
	_, err := io.ReadAll(pipeReader{io.MultiReader(strings.NewReader("x"), errReader{want}), make(chan struct{})})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v", err)
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func TestParseBufferKB(t *testing.T) {
	for raw, want := range map[string]int{"1408\n": 1408, "7 (expanded: 1408)\n": 1408, "X\n": 0, "": 0} {
		if got := parseBufferKB(raw); got != want {
			t.Errorf("%q = %d, want %d", raw, got, want)
		}
	}
}
