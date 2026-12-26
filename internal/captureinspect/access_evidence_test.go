package captureinspect

import "testing"

func TestInspectWarnsWhenWriteBehaviorIsUnmeasured(t *testing.T) {
	for method, want := range map[string]bool{"": true, "snapshot": true, "write_probe": false} {
		f := fixture()
		f["bars"] = []any{map[string]any{"index": 0, "size": 4}}
		f["bar_contents"] = map[string]string{"0": "AQAAAA=="}
		f["bar_profiles"] = map[string]any{"0": map[string]any{
			"size": 4, "method": method, "probes": []any{map[string]any{"offset": 0, "original": 1}},
		}}
		r := Inspect(encoded(t, f))
		if !r.Valid {
			t.Fatalf("method %q: %+v", method, r.Diagnostics)
		}
		got := false
		for _, d := range r.Diagnostics {
			got = got || d.Code == "unmeasured_bar_access"
		}
		if got != want {
			t.Errorf("method %q: warning = %v, want %v", method, got, want)
		}
	}
}
