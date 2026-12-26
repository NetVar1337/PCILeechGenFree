package donor

import (
	"encoding/binary"
	"testing"
)

func TestRepeatSnapshots(t *testing.T) {
	image := func(values ...uint32) []byte {
		var data []byte
		for _, v := range values {
			data = binary.LittleEndian.AppendUint32(data, v)
		}
		return data
	}
	const gone = 0xFFFFFFFF
	tests := []struct {
		name        string
		first       []byte
		later       [][]byte
		wantDone    int
		wantChanged []uint32
	}{
		{"single", image(1, 2), nil, 1, []uint32{0, 0}},
		{"timer", image(1, 0x10), [][]byte{image(1, 0x11), image(1, 0x12)}, 3, []uint32{0, 3}},
		{"change that returns to the first value", image(0), [][]byte{image(4), image(0)}, 3, []uint32{4}},
		{"device disappears", image(1, 2), [][]byte{image(1, 3), image(gone, gone), image(1, 6)}, 2, []uint32{0, 1}},
		{"always all ones", image(gone), [][]byte{image(gone)}, 2, []uint32{0}},
	}
	for _, tc := range tests {
		probes := snapshotRegisters(tc.first, len(tc.first))
		reads := 0
		done := repeatSnapshots(probes, len(tc.later)+1, func() []BARProbeResult {
			data := tc.later[reads]
			reads++
			return snapshotRegisters(data, len(data))
		})
		if done != tc.wantDone {
			t.Errorf("%s: completed = %d, want %d", tc.name, done, tc.wantDone)
		}
		for i, want := range tc.wantChanged {
			if probes[i].ChangedMask != want {
				t.Errorf("%s: register %d changed mask = %#x, want %#x", tc.name, i, probes[i].ChangedMask, want)
			}
			if first := binary.LittleEndian.Uint32(tc.first[i*4:]); probes[i].Original != first {
				t.Errorf("%s: first value overwritten with %#x", tc.name, probes[i].Original)
			}
		}
	}
}
