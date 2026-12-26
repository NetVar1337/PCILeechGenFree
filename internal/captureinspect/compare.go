package captureinspect

import (
	"fmt"
	"strconv"
)

// Difference describes a selected structural change. Nil values mean absent.
type Difference struct {
	Field  string  `json:"field"`
	Before *string `json:"before"`
	After  *string `json:"after"`
}

// Comparison preserves both independent inspections without exposing capture payloads.
type Comparison struct {
	SchemaVersion int          `json:"schema_version"`
	Status        string       `json:"status"`
	Notice        string       `json:"notice"`
	Before        Report       `json:"before"`
	After         Report       `json:"after"`
	Differences   []Difference `json:"differences"`
}

// Compare validates both saved captures and compares selected effective metadata.
// Unchanged is not a claim of byte equality or hardware compatibility.
func Compare(before, after []byte) Comparison {
	beforeReport, beforeContext := inspectWithContext(before)
	afterReport, afterContext := inspectWithContext(after)
	result := Comparison{
		SchemaVersion: 1,
		Status:        "invalid",
		Notice:        "Offline, read-only comparison of selected identity, configuration size, BAR sizes/captured lengths, and model classification only. Unchanged does not mean byte equality, capture or model completeness, hardware compatibility, or driver qualification. Payload/register bytes and host/collection metadata are not compared. No generation or hardware access is performed.",
		Before:        beforeReport,
		After:         afterReport,
		Differences:   []Difference{},
	}
	if beforeContext == nil || afterContext == nil {
		return result
	}
	appendDifference := func(field string, oldValue, newValue *string) {
		result.Differences = append(result.Differences, Difference{Field: field, Before: oldValue, After: newValue})
	}
	addHex := func(field string, oldValue, newValue uint64, digits int) {
		if oldValue != newValue {
			appendDifference(field, new(fmt.Sprintf("0x%0*x", digits, oldValue)), new(fmt.Sprintf("0x%0*x", digits, newValue)))
		}
	}
	addDecimal := func(field string, oldValue, newValue uint64) {
		if oldValue != newValue {
			appendDifference(field, new(strconv.FormatUint(oldValue, 10)), new(strconv.FormatUint(newValue, 10)))
		}
	}
	oldDevice, newDevice := &beforeContext.Device, &afterContext.Device
	addHex("device.vendor_id", uint64(oldDevice.VendorID), uint64(newDevice.VendorID), 4)
	addHex("device.device_id", uint64(oldDevice.DeviceID), uint64(newDevice.DeviceID), 4)
	addHex("device.subsys_vendor_id", uint64(oldDevice.SubsysVendorID), uint64(newDevice.SubsysVendorID), 4)
	addHex("device.subsys_device_id", uint64(oldDevice.SubsysDeviceID), uint64(newDevice.SubsysDeviceID), 4)
	addHex("device.revision_id", uint64(oldDevice.RevisionID), uint64(newDevice.RevisionID), 2)
	addHex("device.class_code", uint64(oldDevice.ClassCode), uint64(newDevice.ClassCode), 6)
	addDecimal("config_space_size", uint64(beforeContext.ConfigSpace.Size), uint64(afterContext.ConfigSpace.Size))
	addDecimal("bars.count", uint64(len(beforeContext.BARs)), uint64(len(afterContext.BARs)))
	type barSize struct {
		present bool
		size    uint64
	}
	var oldSizes, newSizes [6]barSize
	for _, bar := range beforeContext.BARs {
		oldSizes[bar.Index] = barSize{present: true, size: bar.Size}
	}
	for _, bar := range afterContext.BARs {
		newSizes[bar.Index] = barSize{present: true, size: bar.Size}
	}
	for index := range oldSizes {
		oldContents, oldCaptured := beforeContext.BARContents[index]
		newContents, newCaptured := afterContext.BARContents[index]
		sizeDifferent := oldSizes[index] != newSizes[index]
		lengthDifferent := oldCaptured != newCaptured || len(oldContents) != len(newContents)
		if !sizeDifferent && !lengthDifferent {
			continue
		}
		prefix := "bars[" + strconv.Itoa(index) + "]"
		if sizeDifferent {
			var oldSize, newSize *string
			if oldSizes[index].present {
				oldSize = new(strconv.FormatUint(oldSizes[index].size, 10))
			}
			if newSizes[index].present {
				newSize = new(strconv.FormatUint(newSizes[index].size, 10))
			}
			appendDifference(prefix+".size", oldSize, newSize)
		}
		if lengthDifferent {
			var oldLength, newLength *string
			if oldCaptured {
				oldLength = new(strconv.Itoa(len(oldContents)))
			}
			if newCaptured {
				newLength = new(strconv.Itoa(len(newContents)))
			}
			appendDifference(prefix+".captured_length", oldLength, newLength)
		}
	}
	oldModel, newModel := beforeReport.Model, afterReport.Model
	switch {
	case oldModel == nil && newModel == nil:
	case oldModel == nil:
		appendDifference("model.id", nil, new(newModel.ID))
	case newModel == nil:
		appendDifference("model.id", new(oldModel.ID), nil)
	case oldModel.ID != newModel.ID:
		appendDifference("model.id", new(oldModel.ID), new(newModel.ID))
	}
	result.Status = "unchanged"
	if len(result.Differences) > 0 {
		result.Status = "different"
	}
	return result
}
