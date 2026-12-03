package barmodel

import (
	"testing"

	"github.com/sercanarga/pcileechgen/internal/util"
)

func ethernetRegister(t *testing.T, model *BARModel, name string) BARRegister {
	t.Helper()
	for _, reg := range model.Registers {
		if reg.Name == name {
			return reg
		}
	}
	t.Fatalf("register %s not found", name)
	return BARRegister{}
}

func TestEthernetModel_RTL8168HLayout(t *testing.T) {
	data := make([]byte, 4096)
	util.WriteLE32(data, 0x40, 0x54100000)
	model := BuildBARModelForDevice(data, 0x020000, 0x10EC, 0x8168, nil)
	if model == nil {
		t.Fatal("RTL8168h model is nil")
	}

	for name, offset := range map[string]uint32{
		"INTRMASK_STATUS": 0x3C,
		"TXCONFIG":        0x40,
		"RXCONFIG":        0x44,
		"PHYAR":           0x60,
		"PHYSTATUS":       0x6C,
		"ERIAR":           0x74,
		"RXMAXSIZE_DW":    0xD8,
		"CPLUSCMD":        0xE0,
	} {
		if got := ethernetRegister(t, model, name).Offset; got != offset {
			t.Errorf("%s offset = 0x%X, want 0x%X", name, got, offset)
		}
	}
	if got := ethernetRegister(t, model, "TXCONFIG").Reset; got != 0x54100000 {
		t.Errorf("TxConfig = 0x%08X, want donor XID 0x54100000", got)
	}
	if got := ethernetRegister(t, model, "INTRMASK_STATUS"); got.RWMask != 0xFFFF || got.W1CMask != 0xFFFF0000 {
		t.Errorf("legacy interrupt masks = RW 0x%X W1C 0x%X", got.RWMask, got.W1CMask)
	}
}

func TestEthernetModel_RTL8125InterruptLayout(t *testing.T) {
	model := BuildBARModelForDevice(nil, 0x020000, 0x10EC, 0x8125, nil)
	if got := ethernetRegister(t, model, "INTRMASK_8125").Offset; got != 0x38 {
		t.Errorf("IntrMask_8125 offset = 0x%X, want 0x38", got)
	}
	status := ethernetRegister(t, model, "INTRSTATUS_8125")
	if status.Offset != 0x3C || status.W1CMask != 0xFFFFFFFF || status.RWMask != 0 {
		t.Errorf("IntrStatus_8125 = %+v, want W1C at 0x3C", status)
	}
}

func TestEthernetModel_AllFFIsNotDonorState(t *testing.T) {
	data := make([]byte, 4096)
	for i := range data {
		data[i] = 0xFF
	}
	model := buildEthernetBARModel(data)
	if got := ethernetRegister(t, model, "TXCONFIG").Reset; got != 0 {
		t.Errorf("all-0xFF snapshot seeded TxConfig 0x%08X", got)
	}
	if got := ethernetRegister(t, model, "PHYAR").Reset; got != 0x80000000 {
		t.Errorf("PHYAR reset = 0x%08X, want ready bit only", got)
	}
}

func TestEthernetModel_IntelUsesE1000Registers(t *testing.T) {
	model := BuildBARModelForDevice(nil, 0x020000, 0x8086, 0x15B7, nil)
	if model == nil {
		t.Fatal("Intel Ethernet model is nil")
	}
	status := ethernetRegister(t, model, "STATUS")
	if status.Offset != 0x08 || status.Reset != 0x80080783 {
		t.Errorf("Intel STATUS = %+v, want reset 0x80080783 at 0x08", status)
	}
	if modelHasRegister(model, "PHYAR") || modelHasRegister(model, "ERIAR") {
		t.Fatal("Intel NIC inherited Realtek PHYAR/ERIAR registers")
	}
}

func TestEthernetModel_RejectsUnknownVendors(t *testing.T) {
	if model := BuildBARModelForDevice(nil, 0x020000, 0x1234, 0x5678, nil); model != nil {
		t.Fatal("unknown NIC vendor received a fabricated register model")
	}
}
