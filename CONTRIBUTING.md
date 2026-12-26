# Contributing

Start with the portable tests below. They need **Go >=1.26.2**, as declared in [go.mod](go.mod), and no administrator/root access, PCI hardware, VFIO, Vivado, Python, C compiler, or CGO. Use Cursor or any editor; open the repository root so Go can find the module. Git is needed to obtain or update the source, not to run these tests.

Keep host security protections enabled. Software-only contribution checks are not a reason to collect a donor, bind devices, flash firmware, or change device history. See [KNOWN_ISSUES](KNOWN_ISSUES) for safe diagnostic boundaries and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) before importing or redistributing external material.

## Run the portable quick tests

Run all commands from the repository root. `go mod download` downloads the dependencies recorded by the module manifests into Go's module cache; it does not install Vivado or Python packages. Initial dependency/toolchain downloads need network access. Install a suitable Go version first, especially if automatic toolchain downloads are disabled.

### Windows PowerShell

```powershell
go version
go mod download
go test ./internal/util ./internal/color ./internal/board
```

Go must be on `PATH`; reopen the terminal after installing it. Make is not required on Windows for this tier. These are the same package tests used by Windows CI, without `-race` and without a CGO requirement.

### Linux

With Go and GNU Make available:

```sh
go mod download
make test-quick
```

`make test-quick` runs exactly `go test ./internal/util ./internal/color ./internal/board`. The direct Go command also works without Make.

The quick tier covers only utilities, color handling, and board metadata. It does **not** validate the CLI, donor collection, firmware generation, Linux-specific paths, HDL behavior, device compatibility, or synthesis. A pass is a useful first check, not release approval.

For the broader portable package regressions also run by Windows CI:

```sh
go test -count=1 ./internal/donor ./internal/donor/vfio ./internal/firmware/output ./internal/vivado ./cmd/pcileechgen ./internal/capabilities ./internal/captureinspect
```

This command works in PowerShell or a Linux shell. Linux sysfs fixtures and live-profiling tests are selected only on Linux, where the existing Ubuntu CI job still runs them. Portable serialization, validation, and process-reporting tests remain available on Windows. The Vivado startup test uses a local copy of the Go test executable, not a Vivado installation or POSIX shell. Passing these package tests does not imply Windows VFIO or hardware support.

## Inspect declared model capabilities offline

From the repository root, with Go dependencies available:

```sh
go run ./cmd/pcileechgen capabilities
go run ./cmd/pcileechgen capabilities --json
```

These commands report compiled-in model support and limitations without collecting
device data or generating firmware. A built executable also works from another
directory without the source tree or external tools. As with other Go commands,
the initial `go run` may download dependencies or a toolchain; that is separate
from the report itself, which performs no network access.

Treat `implementation_status` and `verification_status` separately. A partial
model may have historical software evidence without complete protocol behavior.
`software-tested` denotes native software-model checks; `simulation-tested`
denotes the cited RTL simulation cases, not physical hardware.
The report does not execute checks or certify the current checkout, a driver, or
physical hardware. Use each evidence reference's scope and source revision when
interpreting it; do not upgrade a model's status merely because a test file exists.

When changing report metadata, retain truthful limitations and cite the actual
bounded evidence. Add hardware-verification claims only with explicit physical
test provenance. Keep both text and JSON outputs usable and keep the command
independent of donor devices, permissions, working directory, and runtime tools.

## Inspect a saved capture without hardware

Given an existing saved capture named `device_context.json`, run from the repository
root:

```sh
go run ./cmd/pcileechgen inspect-capture --input device_context.json
go run ./cmd/pcileechgen inspect-capture --input device_context.json --json
```

Only the supplied file is read. The inspector reuses the capture loader, checks
required identity/configuration fields and data lengths, then reports the matched
model's catalog limitations and historical evidence. Configuration data must
contain exactly 256 or 4096 bytes represented by eight-digit hexadecimal words.
Unknown optional fields are tolerated for forward compatibility. Duplicate fields
in inspected objects and case aliases of structural fields are rejected to prevent
ambiguous interpretation by the capture loader.

A partial BAR prefix, partial model support, or generic class fallback is a warning,
not proof of invalid input. Exit code `0` means structurally valid input (warnings
may remain); `1` means invalid capture contents; `2` means a usage, file-read, or
report-output error. Invalid contents still produce a report, including
`valid: false` in JSON. Usage/read errors write to stderr without JSON on stdout.

This command does not collect or change device state, generate firmware, contact
the network, or certify emulation readiness, driver support, or hardware
compatibility. A built executable needs neither the source tree nor external tools.
The existing `validate --json` flag still names a saved input file; inspection's
`--json` flag selects report output.

Run the focused portable regression tests after changing inspection:

```sh
go test -count=1 ./internal/captureinspect ./internal/capabilities ./cmd/pcileechgen
```

Include malformed/truncated JSON, missing/null required fields, inconsistent
configuration lengths, invalid/partial BAR contents, and unknown class fallback.
Keep diagnostics deterministic and confirm that warnings alone do not cause a
nonzero exit status. Test the compiled command's exit codes as well as report data.

## Compare selected capture metadata offline

Given two existing saved captures named `before.json` and `after.json`, run from the
repository root:

```sh
go run ./cmd/pcileechgen compare-captures --before before.json --after after.json
go run ./cmd/pcileechgen compare-captures --before before.json --after after.json --json
```

For automation that relies on exact exit codes, invoke a built executable directly;
`go run` has its own exit status. Comparison exits `0` for unchanged selected
metadata, `1` for different selected metadata, and `2` for invalid contents or
usage/read/output failures. Invalid contents still produce both inspection reports
and an empty differences array. Usage/read failures do not produce a report.
Different/invalid results also write a short status summary to stderr.

Comparison reuses inspection for both sides and does not reparse validated contexts.
It covers vendor/device/subsystem IDs, revision, class code, configuration size,
BAR count, per-index declared/captured byte lengths, and model ID. BAR array order
is ignored; absent contents and present empty contents are distinct.
JSON differences use hexadecimal ID strings, exact decimal size/count strings, and
`null` for absent values. This preserves large unsigned sizes without rounding.

Unchanged means only the listed fields match, not byte equality, complete
emulation, or hardware/driver compatibility. Payload/register contents,
host/BDF/serial/collection metadata, behavior rules/profiles, and BAR addresses/types
do not participate in comparison, although both files must pass normal inspection.
Do not add raw data dumps or implicit hardware, generation, or network access.

The focused portable command remains:

```sh
go test -count=1 ./internal/captureinspect ./internal/capabilities ./cmd/pcileechgen
```

Existing Windows and Linux CI package jobs run these comparison tests, including
actual-main exit regressions. Cover invalid input on either/both sides, independent
identity/length changes, BAR ordering and presence, partial/generic warnings,
ignored payload changes, deterministic output, and exact large integer values.

## Test the packages you change

Choose package paths from the files you changed and include their affected callers. For example, a board metadata change can be checked in either PowerShell or a Linux shell with:

```sh
go test ./internal/board
```

For a change shared by utilities and color handling:

```sh
go test ./internal/util ./internal/color
```

For other packages, use their actual module-relative paths and inspect their test prerequisites first. Narrowing the package list must not replace coverage of affected callers. Record the command and any skipped tests in the pull request. Windows tests do not exercise files selected by Linux build tags; use Linux for those changes rather than treating a cross-platform pass as equivalent.

## Choose wider checks on Linux

These are separate tiers, not additional portable setup steps. Use a Linux environment with the prerequisites for the checks you select.

| Check | Command | Requirements and scope |
| --- | --- | --- |
| Full Go tests | `make test` | Runs `go test -race -count=1 ./...`. Needs Linux for Linux-specific coverage, a supported race-detector platform, CGO enabled, and a compatible C compiler. Install Tcl (`tclsh`) for generated-Tcl tests. Some Go tests also invoke Verilator and a native compiler when available; review skip messages. |
| Go coverage | `make test-coverage` | Race-enabled Go tests with the same platform/tool caveats; writes coverage output and an HTML report. |
| Go lint | `make lint` | Runs the v2 golangci-lint release pinned in [.golangci-version](.golangci-version) through `go run`; no global golangci-lint install is needed. The first run downloads/builds the tool. Use this target locally as CI does; do not substitute an arbitrary installed version. |
| Combined Go checks | `make check` | Vet, pinned lint, and full Go tests; not an HDL or hardware test. |
| Generated HDL lint | `make hdl-lint` | Go, GNU Make, Bash/POSIX utilities, Python 3, Verilator, and initialized FPGA source submodule. Uses repository fixtures; see [scripts/hdl-lint.sh](scripts/hdl-lint.sh). |
| Cocotb stable matrix | `make cocotb-test-stable` | Linux-style Make/shell environment, Go, initialized FPGA source submodule, Verilator with timing support, native C++ build tools, and Python 3.9–3.13 with `venv` and pip. Defaults to `python3.13`; installs the pinned [Python requirements](tests/cocotb/requirements.txt) in `bin/cocotb-venv`. |

On distributions using apt, Tcl is typically provided by `tcl`, and the C/C++ compiler and Make by `build-essential`; use your distribution's supported packages. Missing `tclsh` or simulator tools can skip tests, so a successful Go exit status alone does not prove those checks ran. Vivado is **not** a prerequisite for the quick tier or fixture-based HDL/Cocotb checks; actual synthesis is outside this contributor quick start.

Initialize only the source submodule needed for the wider fixture/HDL checks:

```sh
git submodule update --init --recursive
```

It is not needed by the three quick-test packages. A source archive without submodule metadata must obtain the matching submodule revision through its source distributor; do not assume an empty `lib/pcileech-fpga` directory is usable.

Cocotb configuration lives in the root [Makefile](Makefile), [tests/cocotb/Makefile](tests/cocotb/Makefile), and [run_matrix.py](tests/cocotb/run_matrix.py). The stable target selects `generic xhci wifi sata gpu`; `make cocotb-test` defaults to that same selection. It is not an all-device matrix or a compatibility promise. The runner enforces Python 3.9–3.13; a newer system Python is not a substitute. For another installed supported interpreter, select it explicitly, for example:

```sh
make cocotb-test-stable COCOTB_PYTHON=python3.12
```

Optional native/VM checks under [vfio-user/Makefile](vfio-user/Makefile) have their own compiler, json-c, OpenSSL, cmocka, libvfio-user, and VM/container prerequisites as applicable; they are not part of `make test-quick` or the Go race-test command. Consult their Makefile and [Dockerfile](vfio-user/Dockerfile) before selecting them. No device or host-security changes are required for this guide.

## Prepare a focused change

Follow existing package conventions and keep unrelated generated output out of the patch. Explain the user-visible behavior, the affected packages, the checks actually run, and any skipped/tool-dependent coverage. Do not claim a quick-test pass validates full Linux, HDL, synthesis, or hardware behavior. Preserve existing license notices and review new dependencies and submodule updates against the third-party inventory.
