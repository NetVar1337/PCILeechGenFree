// Package capabilities reports built-in, bounded device-model metadata without
// inspecting the host, reading source files, or running verification.
package capabilities

import "github.com/sercanarga/pcileechgen/internal/firmware/devclass"

// Evidence identifies documentation or a scoped verification record.
// SourceRevision, when present, identifies the cited source, not this checkout.
type Evidence struct {
	Kind           string `json:"kind"`
	Reference      string `json:"reference"`
	Scope          string `json:"scope"`
	SourceRevision string `json:"source_revision,omitempty"`
}

// Model keeps implementation scope separate from verification evidence.
type Model struct {
	ID                   string     `json:"id"`
	Name                 string     `json:"name"`
	ImplementationStatus string     `json:"implementation_status"`
	VerificationStatus   string     `json:"verification_status"`
	Limitations          []string   `json:"limitations"`
	Evidence             []Evidence `json:"evidence"`
}

// Report is a deterministic snapshot of the metadata compiled into the binary.
type Report struct {
	SchemaVersion int     `json:"schema_version"`
	Scope         string  `json:"scope"`
	Notice        string  `json:"notice"`
	Models        []Model `json:"models"`
}

const (
	historicalRevision = "81f79be40c02c8622e75be89114d2bbe100a2a58"
	stableCI           = "https://github.com/NetVar1337/PCILeechGenFree/actions/runs/51861835453/job/160338385624"
	nativeCI           = "https://github.com/NetVar1337/PCILeechGenFree/actions/runs/51861835453/job/160338385408"
)

// NewReport returns independently owned metadata in the device registry's order.
// It performs no filesystem, network, hardware, or runtime-configuration access.
func NewReport() Report {
	classes := devclass.AllClasses()
	report := Report{
		SchemaVersion: 1,
		Scope:         "Built-in device-class metadata. Verification status describes only the cited bounded software tests, not full protocol support.",
		Notice:        "Offline, read-only report: no tests or hardware verification are performed. Historical CI results apply only to their exact source revision and stated scope; this command does not run checks or certify the current checkout. Hardware-verified status requires explicit physical-test provenance. Recognized profiles, enumeration, and simulation-tested status do not establish completeness, physical-device compatibility, or driver qualification.",
		Models:        make([]Model, 0, len(classes)),
	}
	for _, id := range classes {
		report.Models = append(report.Models, modelForClass(id))
	}
	return report
}

func modelForClass(id string) Model {
	model := Model{
		ID:                   id,
		Name:                 id,
		ImplementationStatus: "partial",
		VerificationStatus:   "not-verified",
		Limitations:          []string{},
		Evidence: []Evidence{{
			Kind:      "registry",
			Reference: "internal/firmware/devclass/strategy.go:AllClasses",
			Scope:     "Recognized device-class ID only; registry membership is not a protocol-support or verification claim.",
		}},
	}

	switch id {
	case devclass.ClassNVMe:
		model.Name = "NVMe"
		model.Limitations = []string{
			"Bounded BRAM-backed model, not a copy of a disk or a complete NVMe implementation; one admin queue and one I/O queue pair, with capacity and resource limits.",
			"Historical native C behavior tests do not establish RTL NVMe simulation coverage or physical storage/driver compatibility.",
		}
		model.Evidence = append(model.Evidence,
			source("profile", "internal/firmware/devclass/nvme.go:nvmeProfile", "NVMe register-profile metadata, not complete command-set support."),
			source("documentation", "KNOWN_ISSUES:SUPPORTED LIMITATIONS", "Documents bounded BRAM storage, queue count, and capacity/resource limits."),
		)
		addNativeEvidence(&model, "test-behavior-nvme", "vfio-user/tests/test_behavior_nvme.c", "Native C model tests including completes_identify_controller, processes_io_write_read_and_flush, and bounded queue/shutdown/error behavior; not RTL or hardware verification.")
	case devclass.ClassXHCI:
		model.Name = "xHCI USB"
		model.Limitations = []string{
			"Partial xHCI/USB behavior; enumeration does not establish complete host data transfers or doorbell handling. Code 10 is documented as reported, not a universal diagnosis.",
			"Capability/register initialization and an unattached-port profile are not USB-device interoperability or full host-controller qualification.",
		}
		model.Evidence = append(model.Evidence,
			source("profile", "internal/firmware/devclass/xhci.go:xhciProfile", "xHCI capability/register profile with no device attached to the port."),
			source("documentation", "KNOWN_ISSUES:SUPPORTED LIMITATIONS", "Explicitly documents partial xHCI transfers/doorbell behavior and a reported Code 10 symptom."),
		)
		addRTLEvidence(&model, "xhci", "tests/cocotb/test_xhci_init.py", "test_xhci_capability_reads, test_xhci_portsc_read, and test_xhci_register_init only; no full USB transfer qualification.")
		addNativeEvidence(&model, "test-behavior-storage", "vfio-user/tests/test_behavior_storage.c:xhci_register_init", "Native C xHCI register-initialization sequence only; not USB data-transfer or hardware verification.")
	case devclass.ClassEthernet:
		model.Name = "Ethernet"
		model.Limitations = []string{
			"Realtek r8169-family register profile; recognizing a network-controller class does not implement every Ethernet controller or its vendor-specific behavior.",
			"Native C link/reset and descriptor-loopback checks are bounded model tests, not physical-network interoperability or a passing Ethernet RTL matrix result.",
		}
		model.Evidence = append(model.Evidence, source("profile", "internal/firmware/devclass/ethernet.go:ethernetProfile", "Realtek r8169-family register-profile metadata; donor-specific TxConfig is noted."))
		addNativeEvidence(&model, "test-behavior-storage", "vfio-user/tests/test_behavior_storage.c", "ethernet_link_status_and_reset and ethernet_descriptor_loopback in the native C model only; not RTL or physical-network verification.")
	case devclass.ClassAudio:
		model.Name = "HD Audio"
		model.Limitations = []string{
			"Intel HDA register profile and bounded reset/command-ring model behavior are not complete audio-controller, codec, or playback/capture support.",
			"Historical native C command-ring testing does not establish an audio RTL matrix pass or real audio-device/driver compatibility.",
		}
		model.Evidence = append(model.Evidence, source("profile", "internal/firmware/devclass/audio.go:audioProfile", "Intel HDA DWORD-packed register-profile metadata and reset/status initialization notes."))
		addNativeEvidence(&model, "test-behavior-hda", "vfio-user/tests/test_behavior_hda.c:reset_and_process_corb", "Native C HDA reset and CORB processing only; not RTL, audio playback/capture, or hardware verification.")
	case devclass.ClassGPU:
		model.Name = "GPU"
		model.Limitations = []string{
			"NVIDIA/AMD register profile exposes only a 4 KiB BRAM window; the profile explicitly excludes access to VRAM.",
			"Register, timer, and fence-model checks do not establish graphics rendering, full GPU protocol support, or display-driver compatibility.",
		}
		model.Evidence = append(model.Evidence, source("profile", "internal/firmware/devclass/gpu.go:gpuProfile", "Documents the 4 KiB BRAM register window and lack of VRAM access."))
		addRTLEvidence(&model, "gpu", "tests/cocotb/test_gpu_init.py", "Bounded GPU register-read/write and read-only register checks; not rendering or VRAM verification.")
		addNativeEvidence(&model, "test-behavior-gpu", "vfio-user/tests/test_behavior_gpu.c:probes_mmio_timer_and_fence", "Native C MMIO timer/fence model probes only; not graphics or hardware verification.")
	case devclass.ClassSATA:
		model.Name = "SATA AHCI"
		model.Limitations = []string{
			"AHCI register profile has an empty port 0; its metadata states that the VFIO behavior exposes no command engine.",
			"Register initialization/readback and native reset self-clear checks do not establish disk I/O or complete AHCI support.",
		}
		model.Evidence = append(model.Evidence, source("profile", "internal/firmware/devclass/sata.go:sataProfile", "Documents empty port 0 and absence of a VFIO command engine."))
		addRTLEvidence(&model, "sata", "tests/cocotb/test_sata_init.py", "Bounded AHCI capability/version/port register reads and GHC BRAM write/readback; not storage-command execution.")
		addNativeEvidence(&model, "test-behavior-storage", "vfio-user/tests/test_behavior_storage.c:ahci_reset_self_clears", "Native C AHCI reset self-clear behavior only; not storage-command or hardware verification.")
	case devclass.ClassWiFi:
		model.Name = "Wi-Fi"
		model.Limitations = []string{
			"Intel/Broadcom and MediaTek vendor profiles are variants of the Wi-Fi class, not complete wireless protocol or radio support.",
			"MediaTek profile documentation places firmware-download engine registers beyond the 4 KiB BRAM window and reports a firmware-download timeout limitation; the Intel-style RTL checks do not verify that variant.",
		}
		model.Evidence = append(model.Evidence,
			source("profile", "internal/firmware/devclass/wifi.go:wifiProfile", "Intel/Broadcom initialization-register profile metadata only."),
			source("profile", "internal/firmware/devclass/mediatek_wifi.go:mediatekWifiProfile", "MediaTek MT7921/MT7922 profile notes document the BRAM window and firmware-download limitation; this is not another class."),
		)
		addRTLEvidence(&model, "wifi", "tests/cocotb/test_wifi_init.py", "Bounded Intel-style CSR/revision/RF-ID and initialization-register read/write checks; not MediaTek firmware download, wireless traffic, or radio verification.")
	case devclass.ClassThunderbolt:
		model.Name = "Thunderbolt"
		model.Limitations = []string{
			"Intel controller register-profile metadata only; profile recognition does not establish Thunderbolt links, tunneling, or attached-device interoperability.",
			"No applicable class-specific protocol test result is established by the cited evidence. Loading a generated fixture is not protocol verification.",
		}
		model.Evidence = append(model.Evidence, source("profile", "internal/firmware/devclass/thunderbolt.go:thunderboltProfile", "Intel Thunderbolt register-profile metadata only; no hardware or protocol-test result is asserted."))
	case devclass.ClassGeneric:
		model.Name = "Generic"
		model.Limitations = []string{
			"Fallback register profile for unrecognized classes; it does not supply the unknown device's class-specific protocol.",
			"Bounded PCI configuration/BAR PIO simulation checks do not establish compatibility with arbitrary devices or drivers.",
		}
		model.Evidence = append(model.Evidence, source("profile", "internal/firmware/devclass/profile.go:genericProfile", "Documents the generic fallback for unrecognized device classes."))
		addRTLEvidence(&model, "generic", "tests/cocotb/test_pio.py", "Bounded generic configuration-space/BAR PIO checks only; not any class-specific device protocol.")
	default:
		model.ImplementationStatus = "unknown"
		model.Limitations = []string{"No reviewed implementation-scope metadata or applicable verification result is available for this registry entry."}
	}

	return model
}

func source(kind, reference, scope string) Evidence {
	return Evidence{Kind: kind, Reference: reference, Scope: scope}
}

func addNativeEvidence(model *Model, target, declaration, scope string) {
	if model.VerificationStatus != "simulation-tested" {
		model.VerificationStatus = "software-tested"
	}
	model.Evidence = append(model.Evidence,
		Evidence{Kind: "test-declaration", Reference: declaration, Scope: scope, SourceRevision: historicalRevision},
		Evidence{Kind: "test-target", Reference: "vfio-user/Makefile:" + target, Scope: "Native C/model test target included in make -C vfio-user test; separate from RTL simulation and hardware.", SourceRevision: historicalRevision},
		Evidence{Kind: "historical-ci", Reference: nativeCI, Scope: "Passed historical VFIO-user behavior tests job at the cited revision. Applicable scope: " + scope + " No checks are run by this report and the current checkout is not certified.", SourceRevision: historicalRevision},
	)
}

func addRTLEvidence(model *Model, class, declaration, scope string) {
	model.VerificationStatus = "simulation-tested"
	model.Evidence = append(model.Evidence,
		Evidence{Kind: "test-declaration", Reference: declaration, Scope: scope, SourceRevision: historicalRevision},
		Evidence{Kind: "test-target", Reference: "Makefile:cocotb-test-stable / COCOTB_STABLE_CASES", Scope: "Stable RTL matrix case " + class + "; the historical stable cases are generic, xhci, wifi, sata, and gpu only.", SourceRevision: historicalRevision},
		Evidence{Kind: "historical-ci", Reference: stableCI, Scope: "Passed historical Cocotb RTL matrix (stable) job at the cited revision. Applicable scope: " + scope + " No checks are run by this report and the current checkout is not certified.", SourceRevision: historicalRevision},
	)
}
