package svgen

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/sercanarga/pcileechgen/internal/donor/behavior"
	"github.com/sercanarga/pcileechgen/internal/firmware/barmodel"
)

// denseModel fills a BAR with one register per stride bytes. The third 1 KiB
// page is read-only and the second is empty, so page mapping and ordering matter.
func denseModel(size int, stride uint32, writable bool) *barmodel.BARModel {
	model := &barmodel.BARModel{Size: size}
	masks := []uint32{0xFFFFFFFF, 0, 0x00FF00F0, 0x0000FFFF, 0x80000001}
	for offset := uint32(0); offset < uint32(size); offset += stride {
		page := offset / blockPageBytes
		if page == 1 {
			continue
		}
		reg := barmodel.BARRegister{Offset: offset, Width: 4, Reset: offset*0x9E3779B1 + 0x5A5A1234, Name: fmt.Sprintf("R%X", offset)}
		if writable && page != 2 {
			reg.RWMask = masks[offset/4%uint32(len(masks))]
			if offset%0x140 == 0x100 {
				reg.RWMask, reg.W1CMask = 0x0000FF00, 0x000000FF
			}
		}
		model.Registers = append(model.Registers, reg)
	}
	return model
}

func denseConfig(model *barmodel.BARModel) *SVGeneratorConfig {
	cfg := testConfig()
	cfg.DeviceClass, cfg.ClassCode, cfg.BARModel = "", 0, model
	return cfg
}

func TestPlanBlockStorageKeepsLogicRegistersInFlops(t *testing.T) {
	model := denseModel(4096, 4, true)
	model.Registers[50].IsFSMDriven = true // 0xC8
	compiled := &CompiledBehavior{Registers: []CompiledBehaviorRegister{{Offset: 0x210}}}
	plan, err := planBlockStorage(model, compiled)
	if err != nil || plan == nil {
		t.Fatalf("plan = %v, error = %v", plan, err)
	}
	// NVMe CC/CSTS, xHCI USBCMD, HDA INTSTS, PHYAR, W1C, FSM and rule-owned.
	for _, offset := range []uint32{0x14, 0x1C, 0x20, 0x24, 0x60, 0x100, 0xC8, 0x210} {
		if plan.offsets[offset] {
			t.Errorf("0x%X must stay in flip-flops", offset)
		}
	}
	if len(plan.Pages) != 3 || plan.WritablePages != 2 || plan.Pages[2].Number != 2 {
		t.Errorf("pages = %+v, writable = %d", plan.Pages, plan.WritablePages)
	}
	if plan.RAMB36() != 3 {
		t.Errorf("RAMB36 = %d, want 3", plan.RAMB36())
	}
	seen := make(map[int]bool)
	for _, reg := range plan.Registers {
		if seen[reg.Word] || reg.Word >= plan.Words() || (reg.RWMask != 0 && reg.Word >= plan.WritableWords()) {
			t.Fatalf("0x%X has bad word %d", reg.Offset, reg.Word)
		}
		seen[reg.Word] = true
	}
}

func TestSmallModelsStayInFlops(t *testing.T) {
	model := denseModel(4096, 4, true)
	model.Registers = model.Registers[:40]
	sv, err := GenerateBarImplDeviceSV(denseConfig(model))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sv, "block_reset_rom") {
		t.Error("small register map moved to block RAM")
	}
}

// Device logic must never name a register that was moved.
func TestDenseClassModelsDeclareEveryNamedRegister(t *testing.T) {
	declared := regexp.MustCompile(`(?m)^\s*reg \[31:0\] (reg_0x[0-9A-F]{8});`)
	used := regexp.MustCompile(`reg_0x[0-9A-F]{8}`)
	for class, code := range map[string]uint32{"nvme": 0x010802, "xhci": 0x0C0330, "audio": 0x040300, "ethernet": 0x020000} {
		t.Run(class, func(t *testing.T) {
			model := barmodel.BuildBARModel(nil, code, nil)
			known := make(map[uint32]bool)
			for _, reg := range model.Registers {
				known[reg.Offset] = true
			}
			for _, reg := range denseModel(4096, 4, true).Registers {
				if !known[reg.Offset] {
					model.Registers = append(model.Registers, reg)
				}
			}
			model.Size = 4096
			cfg := denseConfig(model)
			cfg.DeviceClass, cfg.ClassCode, cfg.HasMSIX = class, code, true
			sv, err := GenerateBarImplDeviceSV(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(sv, "block_write_ram") {
				t.Fatal("dense model did not use block RAM")
			}
			names := make(map[string]bool)
			for _, match := range declared.FindAllStringSubmatch(sv, -1) {
				names[match[1]] = true
			}
			for _, name := range used.FindAllString(sv, -1) {
				if !names[name] {
					t.Errorf("%s used but not declared", name)
				}
			}
			if len(names) > 100 {
				t.Errorf("%d registers left in flip-flops", len(names))
			}
		})
	}
}

func TestBlockStorageWithBehaviorRules(t *testing.T) {
	cfg := denseConfig(denseModel(4096, 4, true))
	cfg.BehaviorRules = &behavior.RuleSet{
		Version: behavior.RuleSchemaVersion, BDF: "0000:03:00.0", BARSize: 4096, ClockHz: BehaviorRTLClockHz,
		InitialState: "initial", UnknownInputPolicy: behavior.UnknownInputIgnore,
		Rules: []behavior.Rule{{
			ID: "r", State: "initial", NextState: "done", Access: behavior.AccessWrite,
			Offset: 0x300, Width: 4, Value: 1, ValueMask: 1,
			Updates: []behavior.RegisterUpdate{{Offset: 0x304, Width: 4, Value: 1, Mask: 1}},
		}},
	}
	sv, err := GenerateBarImplDeviceSV(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sv, "reg [31:0] reg_0x00000304;") || strings.Contains(sv, "written_0x00000304") {
		t.Error("rule-owned register must stay in flip-flops")
	}
}

// Drives the block RAM and flip-flop versions with the same random traffic and
// compares every response, including across resets.
func TestVerilatorBlockRAMMatchesFlops(t *testing.T) {
	for _, tc := range []struct {
		name     string
		size     int
		stride   uint32
		writable bool
	}{{"writable", 4096, 8, true}, {"read_only", 4096, 8, false}, {"large", 16384, 32, true}} {
		// Sequential, with sparse maps: the flip-flop reference is costly to compile.
		t.Run(tc.name, func(t *testing.T) {
			cfg := denseConfig(denseModel(tc.size, tc.stride, tc.writable))
			cfg.BARModuleName = "block_dut"
			block, err := GenerateBarImplDeviceSV(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(block, "block_reset_rom") {
				t.Fatal("model did not use block RAM")
			}
			cfg.BARModuleName = "flop_ref"
			flops, err := renderTemplate("bar_impl_device", cfg) // no storage plan
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(flops, "block_reset_rom") {
				t.Fatal("reference uses block RAM")
			}
			// With only rst as input, the read-only reference's reset block becomes
			// a lookup table, which Verilator miscompiles for this many registers.
			runVerilatorBinary(t, block+"\n"+flops, fmt.Sprintf(blockEquivalenceBench, tc.size), "-fno-table")
		})
	}
}

const blockEquivalenceBench = `
module tb;
timeunit 1ns;
timeprecision 1ps;
localparam int SIZE = %d;
bit clk = 0;
always #5 clk = ~clk;
bit rst = 1;
bit [31:0] wr_addr, wr_data, rd_addr;
bit [3:0] wr_be;
bit wr_valid, rd_valid;
bit [87:0] ctx;
wire [87:0] ctx_a, ctx_b;
wire [31:0] data_a, data_b;
wire valid_a, valid_b;
block_dut a(.rst(rst), .clk(clk), .wr_addr(wr_addr), .wr_data(wr_data), .wr_be(wr_be), .wr_valid(wr_valid),
    .rd_req_ctx(ctx), .rd_req_addr(rd_addr), .rd_req_valid(rd_valid),
    .rd_rsp_ctx(ctx_a), .rd_rsp_data(data_a), .rd_rsp_valid(valid_a));
flop_ref b(.rst(rst), .clk(clk), .wr_addr(wr_addr), .wr_data(wr_data), .wr_be(wr_be), .wr_valid(wr_valid),
    .rd_req_ctx(ctx), .rd_req_addr(rd_addr), .rd_req_valid(rd_valid),
    .rd_rsp_ctx(ctx_b), .rd_rsp_data(data_b), .rd_rsp_valid(valid_b));
int nonzero = 0;
bit [31:0] hot;
initial begin
    repeat (5) @(negedge clk);
    for (int cycle = 0; cycle < 200000; cycle++) begin
        rst = ($urandom_range(0, 999) == 0);
        if (cycle %% 64 == 0) hot = $urandom_range(0, SIZE - 1) & ~32'h3F;
        // Mostly one 64-byte window, so reads often hit recently written words.
        wr_addr = $urandom_range(0, 3) != 0 ? hot + $urandom_range(0, 63) : $urandom_range(0, SIZE + 255);
        rd_addr = $urandom_range(0, 3) != 0 ? hot + $urandom_range(0, 63) : $urandom_range(0, SIZE + 255);
        if ($urandom_range(0, 7) == 0) rd_addr = wr_addr;
        wr_data = $urandom;
        wr_be = 4'($urandom);
        wr_valid = 1'($urandom);
        rd_valid = $urandom_range(0, 3) != 0;
        ctx = {24'($urandom), $urandom, $urandom};
        @(negedge clk);
        if (cycle > 4) begin
            if (valid_a !== valid_b || ctx_a !== ctx_b || data_a !== data_b)
                $fatal(1, "cycle %%0d: block %%h/%%h flops %%h/%%h", cycle, valid_a, data_a, valid_b, data_b);
            if (valid_a && data_a != 0) nonzero++;
        end
    end
    if (nonzero < 8000) $fatal(1, "only %%0d nonzero reads", nonzero);
    $finish;
end
endmodule
`
