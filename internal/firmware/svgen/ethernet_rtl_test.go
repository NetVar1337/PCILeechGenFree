package svgen

import (
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/firmware/barmodel"
)

func TestGenerateBarImplDeviceSV_RTL8168HFSMOffsets(t *testing.T) {
	cfg := ethernetConfig()
	cfg.BARModel = barmodel.BuildBARModelForDevice(nil, 0x020000, 0x10EC, 0x8168, nil)
	cfg.BARModel.Size = 4096
	result, err := GenerateBarImplDeviceSV(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"reg_0x00000060",
		"reg_0x00000074",
		"== 32'h00000060",
		"== 32'h00000074",
	} {
		if !strings.Contains(result, want) {
			t.Errorf("generated Ethernet RTL is missing %q", want)
		}
	}
	if strings.Contains(result, "reg_0x000000DC <= 32'h80000000") {
		t.Error("generated RTL still drives EFUSEAR as PHYAR")
	}
}
