package captureinspect

import "testing"

func TestInspectWarnsAboutChangingRegisters(t *testing.T) {
	for mask, want := range map[int]bool{0: false, 3: true} {
		f := fixture()
		f["bars"] = []any{map[string]any{"index": 0, "size": 4}}
		f["bar_contents"] = map[string]string{"0": "AQAAAA=="}
		f["bar_profiles"] = map[string]any{"0": map[string]any{
			"size": 4, "method": "snapshot", "snapshots": 2,
			"probes": []any{map[string]any{"offset": 0, "original": 1, "changed_mask": mask}},
		}}
		r := Inspect(encoded(t, f))
		if !r.Valid {
			t.Fatal(r.Diagnostics)
		}
		got := false
		for _, d := range r.Diagnostics {
			got = got || d.Code == "changing_bar_registers"
		}
		if got != want {
			t.Errorf("mask %d: warning = %v, want %v", mask, got, want)
		}
	}
}
