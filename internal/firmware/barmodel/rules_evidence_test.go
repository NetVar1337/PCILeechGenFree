package barmodel

import (
	"testing"

	"github.com/sercanarga/pcileechgen/internal/donor/behavior"
)

func TestApplyBehaviorRulesMarksInferredAccess(t *testing.T) {
	model := &BARModel{Size: 4096, Registers: []BARRegister{
		{Offset: 0x10, Width: 4, Access: AccessUnknown},
		{Offset: 0x20, Width: 4, Access: AccessUnknown},
	}}
	set := &behavior.RuleSet{
		Version: behavior.RuleSchemaVersion, BARSize: 4096, ClockHz: behavior.DefaultRuleClockHz, InitialState: "idle",
		InitialRegisters: []behavior.RegisterValue{
			{Offset: 0x10, Width: 4, WritePolicy: &behavior.RegisterWritePolicy{RWMask: 1}},
			{Offset: 0x20, Width: 4, Value: 5},
			{Offset: 0x30, Width: 4, Value: 6},
			{Offset: 0x40, Width: 4, WritePolicy: &behavior.RegisterWritePolicy{RWMask: 1}},
		},
	}
	got, err := ApplyBehaviorRules(model, set)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint32]AccessEvidence{0x10: AccessInferred, 0x20: AccessUnknown, 0x30: AccessUnknown, 0x40: AccessInferred}
	for _, r := range got.Registers {
		if r.Access != want[r.Offset] {
			t.Errorf("0x%X access = %q, want %q", r.Offset, r.Access, want[r.Offset])
		}
	}
}
