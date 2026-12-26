// Package captureinspect inspects saved captures without filesystem or hardware access.
package captureinspect

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/sercanarga/pcileechgen/internal/capabilities"
	"github.com/sercanarga/pcileechgen/internal/donor"
	"github.com/sercanarga/pcileechgen/internal/firmware/devclass"
	"github.com/sercanarga/pcileechgen/internal/pci"
)

var (
	errObjectRequired       = errors.New("expected a capture object")
	errDuplicateObjectField = errors.New("duplicate capture object field")
)

// captureObject rejects duplicate keys before the legacy decoder can merge them.
type captureObject map[string]json.RawMessage

func (object *captureObject) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token == nil {
		*object = nil
		return nil
	}
	if token != json.Delim('{') {
		return errObjectRequired
	}
	fields := make(captureObject)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return errObjectRequired
		}
		if _, duplicate := fields[key]; duplicate {
			return fmt.Errorf("%w: %q", errDuplicateObjectField, key)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		fields[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	*object = fields
	return nil
}

// Diagnostic identifies a structural error or a bounded inspection warning.
type Diagnostic struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Field    string `json:"field"`
	Message  string `json:"message"`
}

// Device summarizes the declared identity without exposing captured payloads.
type Device struct {
	VendorID        uint16 `json:"vendor_id"`
	DeviceID        uint16 `json:"device_id"`
	ClassCode       uint32 `json:"class_code"`
	ConfigSpaceSize int    `json:"config_space_size"`
	BARCount        int    `json:"bar_count"`
}

// Report separates saved-data validity from model and hardware qualification.
type Report struct {
	SchemaVersion int                 `json:"schema_version"`
	Valid         bool                `json:"valid"`
	Notice        string              `json:"notice"`
	Diagnostics   []Diagnostic        `json:"diagnostics"`
	Device        *Device             `json:"device,omitempty"`
	Model         *capabilities.Model `json:"model,omitempty"`
}

func (r *Report) add(severity, code, field, message string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{severity, code, field, message})
	if severity == "error" {
		r.Valid = false
	}
}

// The existing loader accepts case aliases. Reject aliases of fields inspected
// here so preflight and loading cannot interpret different representations.
func (r *Report) rejectFieldAliases(object captureObject, path string, canonicalFields ...string) {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		for _, canonical := range canonicalFields {
			if key != canonical && strings.EqualFold(key, canonical) {
				r.add("error", "ambiguous_field", fmt.Sprintf("%s[%q]", path, key), "Use the canonical field name "+canonical+".")
				break
			}
		}
	}
}

// Inspect validates the saved representation, then reports bounded catalog metadata.
// Valid describes structural validity only, never hardware or driver readiness.
func Inspect(data []byte) Report {
	report, _ := inspectWithContext(data)
	return report
}

func inspectWithContext(data []byte) (Report, *donor.DeviceContext) {
	r := Report{SchemaVersion: 1, Valid: true, Diagnostics: []Diagnostic{}, Notice: "Offline, read-only structural inspection of a saved capture only. Valid does not mean model completeness, hardware compatibility, or driver qualification. Model evidence is historical and scoped to its cited source revision; no tests, generation, or hardware access are performed."}
	var root captureObject
	if err := json.Unmarshal(data, &root); err != nil {
		code, message := "invalid_json", "Expected one complete JSON value without trailing data."
		var wrongRootType *json.UnmarshalTypeError
		if errors.Is(err, errObjectRequired) || errors.As(err, &wrongRootType) {
			code, message = "invalid_root", "Capture root must be an object."
		} else if errors.Is(err, errDuplicateObjectField) {
			code, message = "duplicate_field", "Capture objects must not repeat field names."
		}
		r.add("error", code, "$", message)
		return r, nil
	}
	if root == nil {
		r.add("error", "invalid_root", "$", "Capture root must be an object.")
		return r, nil
	}
	required := func(obj map[string]json.RawMessage, key, field string, dst any) bool {
		raw, ok := obj[key]
		if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			r.add("error", "missing_required_field", field, "Required field must be present and non-null.")
			return false
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			if errors.Is(err, errDuplicateObjectField) {
				r.add("error", "duplicate_field", field, "Capture objects must not repeat field names.")
			} else {
				r.add("error", "invalid_field_type", field, "Field has an invalid type or numeric range.")
			}
			return false
		}
		return true
	}
	r.rejectFieldAliases(root, "$", "device", "config_space_size", "config_space_hex", "bars", "bar_contents", "bar_profiles")
	var identity captureObject
	if required(root, "device", "device", &identity) {
		r.rejectFieldAliases(identity, "device", "vendor_id", "device_id", "class_code")
		var vendorID, deviceID uint16
		var classCode uint32
		required(identity, "vendor_id", "device.vendor_id", &vendorID)
		required(identity, "device_id", "device.device_id", &deviceID)
		if required(identity, "class_code", "device.class_code", &classCode) && classCode > 0xffffff {
			r.add("error", "invalid_class_code", "device.class_code", "Class code must fit in 24 bits.")
		}
	}
	var size int
	sizeOK := required(root, "config_space_size", "config_space_size", &size)
	if sizeOK && size != pci.ConfigSpaceLegacySize && size != pci.ConfigSpaceSize {
		r.add("error", "invalid_config_size", "config_space_size", "Config space size must be 256 or 4096 bytes.")
		sizeOK = false
	}
	var words []json.RawMessage
	if required(root, "config_space_hex", "config_space_hex", &words) {
		if sizeOK && len(words) != size/4 {
			r.add("error", "config_word_count", "config_space_hex", fmt.Sprintf("Expected %d words; got %d.", size/4, len(words)))
		}
		for i, raw := range words {
			var word string
			valid := json.Unmarshal(raw, &word) == nil && len(word) == 8
			if valid {
				for _, c := range word {
					isHex := c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
					if !isHex {
						valid = false
						break
					}
				}
			}
			if !valid {
				r.add("error", "invalid_config_word", fmt.Sprintf("config_space_hex[%d]", i), "Expected exactly eight hexadecimal digits without a prefix or whitespace.")
			}
		}
	}
	// Validate map indices before decoding so aliases cannot silently overwrite data.
	for _, field := range []string{"bar_contents", "bar_profiles"} {
		raw, ok := root[field]
		if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			continue
		}
		var entries captureObject
		if err := json.Unmarshal(raw, &entries); err != nil {
			r.add("error", "invalid_field_type", field, "Expected an object keyed by BAR index.")
			continue
		}
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			idx, err := strconv.Atoi(key)
			entryField := fmt.Sprintf("%s[%q]", field, key)
			if err != nil || idx < 0 || idx > 5 || strconv.Itoa(idx) != key {
				r.add("error", "invalid_bar_index", entryField, "BAR index must be a canonical integer from 0 through 5.")
			}
			if field == "bar_contents" {
				rawValue := bytes.TrimSpace(entries[key])
				if rawValue[0] != '"' {
					r.add("error", "invalid_field_type", entryField, "Captured BAR contents must be a base64 string.")
				}
			}
		}
	}
	if raw, ok := root["bars"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		var entries []json.RawMessage
		if err := json.Unmarshal(raw, &entries); err != nil {
			r.add("error", "invalid_field_type", "bars", "Expected an array of BAR metadata objects.")
		} else {
			for i, entry := range entries {
				field := fmt.Sprintf("bars[%d]", i)
				var bar captureObject
				if err := json.Unmarshal(entry, &bar); err != nil || bar == nil {
					r.add("error", "invalid_field_type", field, "Expected a BAR metadata object.")
					continue
				}
				r.rejectFieldAliases(bar, field, "index", "size")
				var index int
				required(bar, "index", field+".index", &index)
			}
		}
	}
	if !r.Valid {
		return r, nil
	}
	ctx, err := donor.FromJSON(data)
	if err != nil {
		// Loader errors may echo captured values or depend on map iteration order.
		r.add("error", "invalid_capture", "$", "Capture decoding or behavior-rule validation failed; check optional field types, base64 BAR contents, timestamps, and behavior rules.")
		return r, nil
	}
	bars := make(map[int]uint64, len(ctx.BARs))
	for i, bar := range ctx.BARs {
		field := fmt.Sprintf("bars[%d].index", i)
		if bar.Index < 0 || bar.Index > 5 {
			r.add("error", "invalid_bar_index", field, "BAR index must be from 0 through 5.")
			continue
		}
		if _, exists := bars[bar.Index]; exists {
			r.add("error", "duplicate_bar_index", field, "BAR indices must not be duplicated.")
			continue
		}
		bars[bar.Index] = bar.Size
	}
	indices := make([]int, 0, len(ctx.BARContents))
	for idx := range ctx.BARContents {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	for _, idx := range indices {
		field := "bar_contents." + strconv.Itoa(idx)
		size, exists := bars[idx]
		if !exists {
			r.add("error", "undeclared_bar_contents", field, "Captured contents have no declared BAR metadata.")
			continue
		}
		length := uint64(len(ctx.BARContents[idx]))
		if length > size {
			r.add("error", "bar_contents_too_long", field, "Captured contents exceed the declared BAR size.")
		} else if length < size {
			r.add("warning", "partial_bar_contents", field, "Captured contents are a prefix shorter than the declared BAR size.")
		}
		if length > 0 && !ctx.BARProfiles[idx].AccessMeasured() {
			r.add("warning", "unmeasured_bar_access", field, "Register write behavior was not measured; registers without a spec definition are modeled read-only.")
		}
		if changed := ctx.BARProfiles[idx].ChangedRegisters(); changed > 0 {
			r.add("warning", "changing_bar_registers", field, fmt.Sprintf("%d registers changed between snapshots; registers without a device model keep their first captured value.", changed))
		}
	}
	if !r.Valid {
		return r, nil
	}
	r.Device = &Device{VendorID: ctx.Device.VendorID, DeviceID: ctx.Device.DeviceID, ClassCode: ctx.Device.ClassCode, ConfigSpaceSize: ctx.ConfigSpace.Size, BARCount: len(ctx.BARs)}
	class := devclass.StrategyForClassAndVendor(ctx.Device.ClassCode, ctx.Device.VendorID).DeviceClass()
	catalog := capabilities.NewReport()
	for i := range catalog.Models {
		if catalog.Models[i].ID == class {
			r.Model = &catalog.Models[i]
			break
		}
	}
	if class == devclass.ClassGeneric {
		r.add("warning", "generic_fallback", "device.class_code", "No specialized class match; generic metadata is not device support.")
	}
	if r.Model != nil && r.Model.ImplementationStatus != "complete" {
		r.add("warning", "partial_model", "model", "Recognized model has bounded or partial implementation; review its limitations and historical evidence.")
	}
	return r, ctx
}
