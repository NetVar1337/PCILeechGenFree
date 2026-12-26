package barmodel

import (
	"encoding/binary"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/donor"
)

// The live collector only takes read-only snapshots, so every mask is zero. That
// must not turn spec-writable registers into read-only ones.
func TestBuildBARModelForDevice_PassiveProfileKeepsSpecMasks(t *testing.T) {
	const (
		size        = 4096
		extraOffset = 0xF00 // not in any spec table
		extraValue  = 0xCAFE0001
	)
	tests := []struct {
		name               string
		classCode          uint32
		vendorID, deviceID uint16
		writable           uint32 // offset the driver must be able to write
	}{
		{"nvme CC", 0x010802, 0x144D, 0xA808, 0x14},
		{"xhci USBCMD", 0x0C0330, 0x1912, 0x0014, 0x20},
		{"realtek ethernet", 0x020000, 0x10EC, 0x8168, 0x3C},
		{"hd audio GCTL", 0x040300, 0x8086, 0xA170, 0x08},
	}
	for _, tc := range tests {
		data := make([]byte, size)
		profile := &donor.BARProfile{Size: size}
		for off := uint32(0); off < size; off += 4 {
			value := uint32(0)
			switch off {
			case 0x00:
				value = 0x01020304
			case extraOffset:
				value = extraValue
			}
			binary.LittleEndian.PutUint32(data[off:], value)
			profile.Probes = append(profile.Probes, donor.BARProbeResult{Offset: off, Original: value})
		}
		spec := BuildBARModelForDevice(data, tc.classCode, tc.vendorID, tc.deviceID, nil)

		for _, source := range []struct {
			name string
			data []byte
		}{{"with contents", data}, {"profile only", nil}} {
			t.Run(tc.name+"/"+source.name, func(t *testing.T) {
				got := BuildBARModelForDevice(source.data, tc.classCode, tc.vendorID, tc.deviceID, profile)
				regs := make(map[uint32]BARRegister, len(got.Registers))
				for _, r := range got.Registers {
					regs[r.Offset] = r
				}
				for _, want := range spec.Registers {
					if regs[want.Offset] != want {
						t.Errorf("0x%X: got %+v, want %+v", want.Offset, regs[want.Offset], want)
					}
				}
				if regs[tc.writable].RWMask == 0 {
					t.Errorf("0x%X must be writable", tc.writable)
				}
				if extra := regs[extraOffset]; extra.Reset != extraValue || extra.RWMask != 0 {
					t.Errorf("captured non-spec register lost or changed: %+v", extra)
				}
			})
		}
	}
}

func TestBuildBARModelForDevice_ActiveProfileStillWins(t *testing.T) {
	profile := &donor.BARProfile{Size: 4096, Probes: []donor.BARProbeResult{
		{Offset: 0x00, Original: 0x12345678},
		{Offset: 0x14, Original: 0x00460000, RWMask: 0x00000001},
	}}
	model := BuildBARModelForDevice(nil, 0x010802, 0x144D, 0xA808, profile)
	for _, r := range model.Registers {
		if r.Offset == 0x14 {
			if r.RWMask != 0x00000001 {
				t.Errorf("CC RWMask = 0x%08X, want the measured 0x00000001", r.RWMask)
			}
			return
		}
	}
	t.Error("CC not found")
}
