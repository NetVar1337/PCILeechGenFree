package captureinspect

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func assertComparisonDifferences(t *testing.T, result Comparison, want []Difference) {
	t.Helper()
	if result.Status != "different" || !result.Before.Valid || !result.After.Valid || !reflect.DeepEqual(result.Differences, want) {
		t.Fatalf("comparison = %+v; differences = %+v, want %+v", result, result.Differences, want)
	}
}

func TestCompareIdentityAndConfig(t *testing.T) {
	for _, test := range []struct {
		field  string
		value  any
		before string
		after  string
	}{
		{"vendor_id", 0xabcd, "0x1234", "0xabcd"},
		{"device_id", 1, "0x5678", "0x0001"},
		{"subsys_vendor_id", 2, "0x0000", "0x0002"},
		{"subsys_device_id", 3, "0x0000", "0x0003"},
		{"revision_id", 4, "0x00", "0x04"},
		{"class_code", 0x010801, "0x010802", "0x010801"},
	} {
		t.Run(test.field, func(t *testing.T) {
			after := fixture()
			fixtureDevice(t, after)[test.field] = test.value
			want := []Difference{{"device." + test.field, new(test.before), new(test.after)}}
			if test.field == "class_code" {
				want = append(want, Difference{"model.id", new("nvme"), new("generic")})
			}
			assertComparisonDifferences(t, Compare(encoded(t, fixture()), encoded(t, after)), want)
		})
	}
	after := fixture()
	after["config_space_size"] = 4096
	after["config_space_hex"] = strings.Fields(strings.Repeat("00000000 ", 1024))
	assertComparisonDifferences(t, Compare(encoded(t, fixture()), encoded(t, after)), []Difference{{"config_space_size", new("256"), new("4096")}})
	after = fixture()
	fixtureDevice(t, after)["class_code"] = 0xffffff
	result := Compare(encoded(t, fixture()), encoded(t, after))
	assertComparisonDifferences(t, result, []Difference{
		{"device.class_code", new("0x010802"), new("0xffffff")},
		{"model.id", new("nvme"), new("generic")},
	})
	found := false
	for _, diagnostic := range result.After.Diagnostics {
		if diagnostic.Code == "generic_fallback" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing generic fallback warning")
	}
}

func TestCompareLogicalBARsAndExactSizes(t *testing.T) {
	before, after := fixture(), fixture()
	before["bars"] = []any{map[string]any{"index": 5, "size": uint64(18446744073709551615)}, map[string]any{"index": 0, "size": 8}}
	after["bars"] = []any{map[string]any{"index": 0, "size": 16}, map[string]any{"index": 5, "size": uint64(18446744073709551614)}}
	before["bar_contents"] = map[string]string{"0": "AA=="}
	after["bar_contents"] = map[string]string{"0": "AAA="}
	result := Compare(encoded(t, before), encoded(t, after))
	assertComparisonDifferences(t, result, []Difference{
		{"bars[0].size", new("8"), new("16")},
		{"bars[0].captured_length", new("1"), new("2")},
		{"bars[5].size", new("18446744073709551615"), new("18446744073709551614")},
	})
	payload := encoded(t, result)
	if !bytes.Contains(payload, []byte(`"before":"18446744073709551615"`)) {
		t.Fatal(string(payload))
	}
	before, after = fixture(), fixture()
	after["bars"] = []any{map[string]any{"index": 2, "size": 0}}
	after["bar_contents"] = map[string]string{"2": ""}
	want := []Difference{
		{"bars.count", new("0"), new("1")},
		{"bars[2].size", nil, new("0")},
		{"bars[2].captured_length", nil, new("0")},
	}
	assertComparisonDifferences(t, Compare(encoded(t, before), encoded(t, after)), want)
	reverse := []Difference{
		{"bars.count", new("1"), new("0")},
		{"bars[2].size", new("0"), nil},
		{"bars[2].captured_length", new("0"), nil},
	}
	assertComparisonDifferences(t, Compare(encoded(t, after), encoded(t, before)), reverse)
	before["bars"] = after["bars"]
	result = Compare(encoded(t, before), encoded(t, after))
	assertComparisonDifferences(t, result, []Difference{{"bars[2].captured_length", nil, new("0")}})
	if !bytes.Contains(encoded(t, result), []byte(`"before":null,"after":"0"`)) {
		t.Fatal("absent and zero must remain distinct JSON values")
	}
}

func TestCompareIgnoresPayloadMetadataAndOrdering(t *testing.T) {
	before, after := fixture(), fixture()
	before["bars"] = []any{map[string]any{"index": 4, "size": 4}, map[string]any{"index": 0, "size": 8}}
	after["bars"] = []any{map[string]any{"index": 0, "size": 8, "address": 4096}, map[string]any{"index": 4, "size": 4}}
	before["bar_contents"] = map[string]string{"4": "AA=="}
	after["bar_contents"] = map[string]string{"4": "/w=="}
	after["config_space_hex"] = strings.Fields(strings.Repeat("ffffffff ", 64))
	after["hostname"] = "private-host"
	after["tool_version"] = "different"
	after["collected_at"] = "2026-01-01T00:00:00Z"
	after["nvme_identity"] = map[string]any{"serial": "private-serial"}
	fixtureDevice(t, after)["bdf"] = map[string]any{"bus": 1, "device": 2, "function": 3}
	compact := encoded(t, before)
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, compact, "", "  "); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2][]byte{{compact, compact}, {compact, formatted.Bytes()}, {compact, encoded(t, after)}} {
		result := Compare(pair[0], pair[1])
		if result.Status != "unchanged" || result.Differences == nil || len(result.Differences) != 0 || !result.Before.Valid || !result.After.Valid {
			t.Fatalf("%+v", result)
		}
		payload := string(encoded(t, result))
		if strings.Contains(payload, "private-") || strings.Contains(payload, "ffffffff") {
			t.Fatal("leaked capture data")
		}
	}
}

func TestCompareWarningOnlyGenericAndEffectiveDefaults(t *testing.T) {
	before, after := fixture(), fixture()
	fixtureDevice(t, before)["class_code"] = 0xffffff
	fixtureDevice(t, after)["class_code"] = 0xffffff
	fixtureDevice(t, after)["subsys_vendor_id"] = 0
	fixtureDevice(t, after)["subsys_device_id"] = 0
	fixtureDevice(t, after)["revision_id"] = 0
	before["bars"] = []any{map[string]any{"index": 1, "size": 8}}
	after["bars"] = before["bars"]
	// Capturing a prefix adds an inspection warning, not a structural size change.
	before["bar_contents"] = map[string]string{"1": "AA=="}
	after["bar_contents"] = map[string]string{"1": "/w=="}
	result := Compare(encoded(t, before), encoded(t, after))
	if result.Status != "unchanged" || !result.Before.Valid || !result.After.Valid || len(result.Differences) != 0 {
		t.Fatalf("%+v", result)
	}
	codes := map[string]bool{}
	for _, diagnostic := range result.After.Diagnostics {
		codes[diagnostic.Code] = true
	}
	if !codes["generic_fallback"] || !codes["partial_bar_contents"] {
		t.Fatalf("missing bounded warnings: %+v", result.After.Diagnostics)
	}
}

func TestCompareInvalidSidesPreserveBothReports(t *testing.T) {
	missing := fixture()
	delete(missing, "device")
	inconsistent := fixture()
	inconsistent["bar_contents"] = map[string]string{"0": "AA=="}
	duplicate := strings.TrimSuffix(string(encoded(t, fixture())), "}") + `,"device":{}}`
	for _, invalid := range [][]byte{[]byte("{"), encoded(t, missing), encoded(t, inconsistent), []byte(duplicate)} {
		valid := encoded(t, fixture())
		for _, pair := range [][2][]byte{{invalid, valid}, {valid, invalid}, {invalid, invalid}} {
			result := Compare(pair[0], pair[1])
			if result.Status != "invalid" || result.Differences == nil || len(result.Differences) != 0 {
				t.Fatalf("%+v", result)
			}
			if !reflect.DeepEqual(result.Before, Inspect(pair[0])) || !reflect.DeepEqual(result.After, Inspect(pair[1])) {
				t.Fatal("independent inspection diagnostics changed")
			}
		}
	}
}

func TestCompareDeterministicOrderingAndIsolation(t *testing.T) {
	before, after := fixture(), fixture()
	before["bars"] = []any{map[string]any{"index": 0, "size": 8}}
	before["bar_contents"] = map[string]string{"0": ""}
	fixtureDevice(t, after)["vendor_id"] = 1
	fixtureDevice(t, after)["device_id"] = 2
	fixtureDevice(t, after)["subsys_vendor_id"] = 3
	fixtureDevice(t, after)["subsys_device_id"] = 4
	fixtureDevice(t, after)["revision_id"] = 5
	fixtureDevice(t, after)["class_code"] = 0xffffff
	after["config_space_size"] = 4096
	after["config_space_hex"] = strings.Fields(strings.Repeat("00000000 ", 1024))
	after["bars"] = []any{map[string]any{"index": 5, "size": 8}, map[string]any{"index": 0, "size": 4}}
	after["bar_contents"] = map[string]string{"5": "", "0": "AA=="}
	oldData, newData := encoded(t, before), encoded(t, after)
	result := Compare(oldData, newData)
	fields := make([]string, 0, len(result.Differences))
	for _, difference := range result.Differences {
		fields = append(fields, difference.Field)
	}
	want := []string{"device.vendor_id", "device.device_id", "device.subsys_vendor_id", "device.subsys_device_id", "device.revision_id", "device.class_code", "config_space_size", "bars.count", "bars[0].size", "bars[0].captured_length", "bars[5].size", "bars[5].captured_length", "model.id"}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields %v, want %v", fields, want)
	}
	baseline := encoded(t, result)
	for range 5 {
		if !bytes.Equal(baseline, encoded(t, Compare(oldData, newData))) {
			t.Fatal("nondeterministic comparison JSON")
		}
	}
	*result.Differences[0].Before = "mutated"
	result.Before.Device.VendorID = 0
	result.Before.Model.ID = "mutated"
	result.Before.Diagnostics[0].Message = "mutated"
	if !bytes.Equal(baseline, encoded(t, Compare(oldData, newData))) {
		t.Fatal("comparison retains mutable shared state")
	}
	same := Compare(oldData, oldData)
	same.Before.Device.VendorID = 0
	same.Before.Model.ID = "mutated"
	same.Before.Diagnostics[0].Message = "mutated"
	if same.After.Device.VendorID != 4660 || same.After.Model.ID != "nvme" || same.After.Diagnostics[0].Message == "mutated" {
		t.Fatal("before and after reports alias")
	}
}
