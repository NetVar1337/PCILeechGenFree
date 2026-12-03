package devclass

import (
	"github.com/sercanarga/pcileechgen/internal/pci"
	"github.com/sercanarga/pcileechgen/internal/util"
)

type ethernetStrategy struct{ baseStrategy }

func (s *ethernetStrategy) ScrubBAR(data []byte) {
	s.ScrubBARForDevice(data, 0)
}

func (s *ethernetStrategy) ScrubBARForDevice(data []byte, deviceID uint16) {
	if len(data) < 0x40 {
		return
	}
	util.WriteLE32(data, 0x00, 0xBEADDE02) // MAC0-3
	util.WriteLE32(data, 0x04, 0x000000EF) // MAC4-5
	data[0x37] = 0x0C                      // RxEn | TxEn
	if IsRTL8125Family(deviceID) {
		util.WriteLE32(data, 0x38, 0x00000000) // IntrMask_8125 off
		util.WriteLE32(data, 0x3C, 0x00000000) // IntrStatus_8125
	} else {
		util.WriteLE32(data, 0x3C, 0x00000000) // IntrMask off / IntrStatus ack
	}
	// Preserve TxConfig: its XID bits identify the donor's actual revision.
	util.WriteLE32(data, 0x44, 0x00000E00) // RxConfig
	if len(data) >= 0x64 {
		util.WriteLE32(data, 0x60, 0x80000000) // PHYAR ready
	}
	if len(data) >= 0x70 {
		util.WriteLE32(data, 0x6C, 0x00000013) // link up, 1GbE, full duplex
	}
	if len(data) >= 0x78 {
		util.WriteLE32(data, 0x74, 0x80000000) // ERIAR done
	}
	if len(data) >= 0xDC {
		util.WriteLE32(data, 0xD8, 0x3FFF0000) // RxMaxSize at 0xDA
	}
	if len(data) >= 0xE4 {
		util.WriteLE32(data, 0xE0, 0x00002060) // CPlusCmd
	}
}

// IsRTL8125Family selects the interrupt layout used by RTL8125 and newer
// Realtek chips handled by r8169. Device zero retains the legacy default.
func IsRTL8125Family(deviceID uint16) bool {
	switch deviceID {
	case 0x8125, 0x8126, 0x8127:
		return true
	default:
		return false
	}
}

func (s *ethernetStrategy) PostInitRegisters(regs map[uint32]*uint32) {
	if v, ok := regs[0x34]; ok {
		*v |= 0x0C000000 // ChipCmd @ byte 0x37
	}
	if v, ok := regs[0x6C]; ok {
		*v |= 0x00000013 // LinkStatus | FullDup | 1000bpsF
	}
}

func ethernetProfile() *DeviceProfile {
	return &DeviceProfile{
		ClassName:         "Ethernet",
		PreferredBAR:      2,
		MinBARSize:        4096,
		Uses64BitBAR:      true,
		BARIsPrefetchable: false,

		PrefersMSIX:    true,
		MinMSIXVectors: 3,

		ExpectedCaps: []uint8{
			pci.CapIDPowerManagement,
			pci.CapIDMSIX,
			pci.CapIDPCIExpress,
		},
		ExpectedExtCaps: []uint16{
			pci.ExtCapIDAER,
			pci.ExtCapIDLTR,
			pci.ExtCapIDDeviceSerialNumber,
		},

		SupportsPME:   true,
		MaxPowerState: 3,

		BARDefaults: []BARDefault{
			{Offset: 0x00, Width: 4, Name: "MAC0_3", Reset: 0xBEADDE02, RWMask: 0xFFFFFFFF},
			{Offset: 0x04, Width: 4, Name: "MAC4_5", Reset: 0x000000EF, RWMask: 0xFFFFFFFF},
			{Offset: 0x34, Width: 4, Name: "CHIPCMD_DW", Reset: 0x0C000000, RWMask: 0xFF000000},
			{Offset: 0x3C, Width: 4, Name: "INTRMASK_STATUS", Reset: 0x00000000, RWMask: 0x0000FFFF, W1CMask: 0xFFFF0000, IsRW1C: true},
			{Offset: 0x40, Width: 4, Name: "TXCONFIG", Reset: 0x00000000, RWMask: 0x00FF0000},
			{Offset: 0x44, Width: 4, Name: "RXCONFIG", Reset: 0x00000E00, RWMask: 0xFFFF7FFF},
			{Offset: 0x60, Width: 4, Name: "PHYAR", Reset: 0x80000000, RWMask: 0xFFFFFFFF, IsFSMDriven: true},
			{Offset: 0x6C, Width: 4, Name: "PHYSTATUS", Reset: 0x00000013, RWMask: 0x00000000},
			{Offset: 0x74, Width: 4, Name: "ERIAR", Reset: 0x80000000, RWMask: 0xFFFFFFFF, IsFSMDriven: true},
			{Offset: 0xD8, Width: 4, Name: "RXMAXSIZE_DW", Reset: 0x3FFF0000, RWMask: 0xFFFF0000},
			{Offset: 0xE0, Width: 4, Name: "CPLUSCMD", Reset: 0x00002060, RWMask: 0x00002063},
		},

		Notes: "Realtek r8169-family profile. BAR2 is the usual primary MMIO region. " +
			"MAC address is at 0x00, ChipCmd at 0x37, PHYAR at 0x60, ERIAR at 0x74, " +
			"RxMaxSize at 0xDA, and CPlusCmd at 0xE0. TxConfig XID is donor-specific.",
	}
}
