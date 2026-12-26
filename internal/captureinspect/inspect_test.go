package captureinspect

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func fixture() map[string]any {
	words := make([]string, 64)
	for i := range words {
		words[i] = "00000000"
	}
	return map[string]any{"device": map[string]any{"vendor_id": 4660, "device_id": 22136, "class_code": 0x010802}, "config_space_size": 256, "config_space_hex": words}
}
func fixtureDevice(t *testing.T, capture map[string]any) map[string]any {
	t.Helper()
	device, ok := capture["device"].(map[string]any)
	if !ok {
		t.Fatal("fixture device must be an object")
	}
	return device
}

func encoded(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func assertInvalid(t *testing.T, b []byte) Report {
	t.Helper()
	r := Inspect(b)
	if r.Valid || r.Model != nil {
		t.Fatalf("invalid capture matched: %+v", r)
	}
	found := false
	for _, d := range r.Diagnostics {
		if d.Severity == "error" && d.Code != "" && d.Field != "" && d.Message != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing usable error: %+v", r)
	}
	return r
}
func TestMalformedJSON(t *testing.T) {
	for _, s := range []string{"", "{", "{broken}", "{} {}", "null", "1", "[]", "\"x\""} {
		t.Run(s, func(t *testing.T) {
			r := assertInvalid(t, []byte(s))
			if !json.Valid([]byte(s)) && r.Diagnostics[0].Code != "invalid_json" {
				t.Fatal(r.Diagnostics)
			}
		})
	}
}
func TestAmbiguousStructuralFields(t *testing.T) {
	base := strings.TrimSuffix(string(encoded(t, fixture())), "}")
	for name, suffix := range map[string]string{
		"duplicate root field":      `,"config_space_size":256}`,
		"size case alias":           `,"CONFIG_SPACE_SIZE":4096}`,
		"word case alias":           `,"CONFIG_SPACE_HEX":["00000000"]}`,
		"device case alias":         `,"DEVICE":{"class_code":16777216}}`,
		"duplicate BAR maps":        `,"bar_profiles":{"6":null},"bar_profiles":{}}`,
		"duplicate BAR map entries": `,"bar_profiles":{"0":null,"0":null}}`,
	} {
		t.Run(name, func(t *testing.T) { assertInvalid(t, []byte(base+suffix)) })
	}
	for _, identity := range []string{
		`{"vendor_id":1,"device_id":2,"class_code":67586,"CLASS_CODE":16777216}`,
		`{"vendor_id":1,"device_id":2,"class_code":67586,"class_code":67586}`,
	} {
		f := fixture()
		f["device"] = json.RawMessage(identity)
		assertInvalid(t, encoded(t, f))
	}
	for _, bar := range []string{
		`{"index":0,"Index":1,"size":4}`,
		`{"index":0,"size":4,"SIZE":8}`,
		`{"index":0,"index":1,"size":4}`,
	} {
		f := fixture()
		f["bars"] = []json.RawMessage{json.RawMessage(bar)}
		assertInvalid(t, encoded(t, f))
	}
}

func TestRequiredFields(t *testing.T) {
	for _, key := range []string{"device", "config_space_size", "config_space_hex"} {
		for _, mode := range []string{"missing", "null", "wrong"} {
			t.Run(key+mode, func(t *testing.T) {
				f := fixture()
				switch mode {
				case "missing":
					delete(f, key)
				case "null":
					f[key] = nil
				default:
					f[key] = true
				}
				assertInvalid(t, encoded(t, f))
			})
		}
	}
	for _, key := range []string{"vendor_id", "device_id", "class_code"} {
		for _, value := range []any{nil, "123", -1, 1.5, 16777216} {
			t.Run(key, func(t *testing.T) {
				f := fixture()
				fixtureDevice(t, f)[key] = value
				assertInvalid(t, encoded(t, f))
			})
		}
		f := fixture()
		delete(fixtureDevice(t, f), key)
		assertInvalid(t, encoded(t, f))
	}
}
func TestConfigBoundsAndWords(t *testing.T) {
	for _, size := range []any{-1, 0, 255, 257, 4097, 1e20} {
		f := fixture()
		f["config_space_size"] = size
		assertInvalid(t, encoded(t, f))
	}
	for _, count := range []int{0, 63, 65, 1024} {
		f := fixture()
		f["config_space_hex"] = strings.Fields(strings.Repeat("00000000 ", count))
		assertInvalid(t, encoded(t, f))
	}
	for _, word := range []any{"", "0000000", "000000000", "0x000000", "0000000g", "00000000tail", " 0000000", nil, 0} {
		f := fixture()
		words := make([]any, 64)
		for i := range words {
			words[i] = "00000000"
		}
		words[0] = word
		f["config_space_hex"] = words
		assertInvalid(t, encoded(t, f))
	}
	f := fixture()
	f["config_space_size"] = 4096
	f["config_space_hex"] = strings.Fields(strings.Repeat("aBcD0123 ", 1024))
	if r := Inspect(encoded(t, f)); !r.Valid {
		t.Fatal(r)
	}
}
func TestExtendedConfigRejectsExcessWords(t *testing.T) {
	f := fixture()
	f["config_space_size"] = 4096
	f["config_space_hex"] = strings.Fields(strings.Repeat("00000000 ", 1025))
	assertInvalid(t, encoded(t, f))
}

func TestBARIndexDiagnosticsEscapeControlCharacters(t *testing.T) {
	f := fixture()
	f["bar_contents"] = map[string]string{"\x1b[31m\n": "AA=="}
	report := assertInvalid(t, encoded(t, f))
	for _, diagnostic := range report.Diagnostics {
		if strings.ContainsAny(diagnostic.Field, "\x1b\n\r") {
			t.Fatalf("diagnostic contains raw terminal controls: %q", diagnostic.Field)
		}
	}
}

func TestBARContents(t *testing.T) {
	for _, value := range []any{nil, 0, true, []string{"AA=="}, map[string]string{"data": "AA=="}} {
		f := fixture()
		f["bars"] = []any{map[string]any{"index": 0, "size": 4}}
		f["bar_contents"] = map[string]any{"0": value}
		assertInvalid(t, encoded(t, f))
	}
	for _, bars := range []any{[]any{map[string]any{"index": -1}}, []any{map[string]any{"index": 6}}, []any{map[string]any{"index": 0}, map[string]any{"index": 0}}} {
		f := fixture()
		f["bars"] = bars
		assertInvalid(t, encoded(t, f))
	}
	for _, contents := range []map[string]string{{"0": "!"}, {"6": "AA=="}, {"-1": "AA=="}, {"wat": "AA=="}, {"0": "AAAAAA=="}, {"01": "AA=="}} {
		f := fixture()
		f["bars"] = []any{map[string]any{"index": 0, "size": 2}}
		f["bar_contents"] = contents
		assertInvalid(t, encoded(t, f))
	}
	f := fixture()
	f["bar_contents"] = map[string]string{"0": "AA=="}
	assertInvalid(t, encoded(t, f))
	f["bars"] = []any{map[string]any{"index": 0, "size": 4}}
	r := Inspect(encoded(t, f))
	if !r.Valid {
		t.Fatal(r)
	}
	found := false
	for _, d := range r.Diagnostics {
		if d.Code == "partial_bar_contents" && d.Severity == "warning" {
			found = true
		}
	}
	if !found {
		t.Fatal(r)
	}
}
func TestOptionalMetadataAndDeterministicErrors(t *testing.T) {
	f := fixture()
	f["hostname"] = "private-host"
	f["nvme_identity"] = map[string]any{"serial": "private-serial"}
	f["bar_contents"] = map[string]string{"z": "!", "-1": "!", "6": "!"}
	b := encoded(t, f)
	first := assertInvalid(t, b)
	for range 12 {
		if !reflect.DeepEqual(first, Inspect(b)) {
			t.Fatal("map-derived errors changed order")
		}
	}
	output := string(encoded(t, first))
	if strings.Contains(output, "private-host") || strings.Contains(output, "private-serial") {
		t.Fatal("capture identity leaked")
	}
	for _, bars := range []any{[]any{nil}, []any{map[string]any{"size": 4}}, []any{map[string]any{"index": nil}}} {
		barCapture := fixture()
		barCapture["bars"] = bars
		assertInvalid(t, encoded(t, barCapture))
	}
	f = fixture()
	f["bars"] = []any{map[string]any{"index": 0, "size": 2}}
	f["bar_contents"] = map[string]string{"0": "AAA="}
	if r := Inspect(encoded(t, f)); !r.Valid {
		t.Fatal(r)
	}
	f["tool_version"] = 42
	assertInvalid(t, encoded(t, f))
}
func TestModelsAndIsolation(t *testing.T) {
	for _, tc := range []struct {
		class int
		model string
	}{{0x010802, "nvme"}, {0x0c0330, "xhci"}, {0xffffff, "generic"}} {
		f := fixture()
		fixtureDevice(t, f)["class_code"] = tc.class
		f["future_field"] = true
		b := encoded(t, f)
		r := Inspect(b)
		if !r.Valid || r.Model == nil || r.Model.ID != tc.model {
			t.Fatal(r)
		}
		if !reflect.DeepEqual(r, Inspect(b)) {
			t.Fatal("nondeterministic report")
		}
		r.Model.Limitations[0] = "mutated"
		if Inspect(b).Model.Limitations[0] == "mutated" {
			t.Fatal("shared metadata")
		}
	}
	isolationFixture := fixture()
	isolationFixture["bars"] = []any{map[string]any{"index": 0, "size": 4}}
	isolationFixture["bar_contents"] = map[string]string{"0": "AA=="}
	r := Inspect(encoded(t, isolationFixture))
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(encoded(t, r), &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"schema_version", "valid", "notice", "diagnostics", "device", "model"} {
		if len(raw[k]) == 0 {
			t.Fatalf("missing JSON key %s", k)
		}
	}
	if !strings.Contains(strings.ToLower(r.Notice), "structural") || !strings.Contains(strings.ToLower(r.Notice), "hardware") {
		t.Fatal(r.Notice)
	}
	if len(r.Model.Evidence) == 0 || len(r.Model.Limitations) == 0 {
		t.Fatal("model scope/evidence missing")
	}
	var device map[string]any
	if err := json.Unmarshal(raw["device"], &device); err != nil {
		t.Fatal(err)
	}
	if device["vendor_id"] != float64(4660) || device["class_code"] != float64(0x010802) || device["config_space_size"] != float64(256) {
		t.Fatal(device)
	}
	r.Model.Evidence[0].Scope = "mutated"
	r.Diagnostics[0].Message = "mutated"
	fresh := Inspect(encoded(t, isolationFixture))
	if fresh.Model.Evidence[0].Scope == "mutated" || fresh.Diagnostics[0].Message == "mutated" {
		t.Fatal("shared report slices")
	}
}
