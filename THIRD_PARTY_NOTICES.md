# Third-party notices and license inventory

This inventory identifies components and the notices that must be reviewed when using or redistributing them. **It does not grant rights, replace license texts, or certify that a release is cleared for distribution.** A component's own notices and applicable vendor agreements govern that component; the repository's top-level license does not automatically cover submodules, dependencies, IP cores, netlists, or generated vendor output.

## Project license

[LICENSE.md](LICENSE.md) contains **PolyForm Noncommercial License 1.0.0**. Its permitted-purpose, distribution, notice, and other conditions apply to the project material offered under it. Preserve the license or its required URL and any applicable `Required Notice:` lines when distributing that material. This is not a general commercial-use permission. Third-party permissions and restrictions remain separate.

“**The Unlicense**” names a public-domain dedication with fallback license terms; it does **not** mean “no license.” Conversely, a missing license notice grants no implied permission. No blanket Unlicense grant is established for the FPGA fork by the local notices described below; the former README label “Unlicensed” was not a reliable description of this mixed-license tree.

## Go dependencies

Versions and direct/indirect classifications below come from [go.mod](go.mod). License links point to the corresponding upstream version, not to a mutable default branch.

| Component | Version / relationship | License evidence and attribution |
| --- | --- | --- |
| `github.com/spf13/cobra` | v1.10.2, direct | [Apache-2.0 license](https://github.com/spf13/cobra/blob/v1.10.2/LICENSE.txt). Retain applicable source attributions and any notices shipped with the exact distribution. |
| `golang.org/x/sys` | v0.48.0, direct | [BSD-3-Clause](https://github.com/golang/sys/blob/v0.48.0/LICENSE), copyright 2009 The Go Authors. |
| `gopkg.in/yaml.v3` | v3.0.1, direct | [Mixed MIT and Apache-2.0, by file](https://github.com/go-yaml/yaml/blob/v3.0.1/LICENSE), not an arbitrary choice of either license for every file; see below. |
| `github.com/inconshreveable/mousetrap` | v1.1.0, indirect | [Apache-2.0](https://github.com/inconshreveable/mousetrap/blob/v1.1.0/LICENSE), copyright 2022 Alan Shreve. |
| `github.com/spf13/pflag` | v1.0.10, indirect | [BSD-3-Clause](https://github.com/spf13/pflag/blob/v1.0.10/LICENSE), copyright 2012 Alex Ogier and The Go Authors. |

The YAML license explicitly keeps these libyaml-derived files under **MIT**: `apic.go`, `emitterc.go`, `parserc.go`, `readerc.go`, `scannerc.go`, `writerc.go`, `yamlh.go`, and `yamlprivateh.go`. Its notices credit Kirill Simonov (2006–2010 and 2006–2011); the remaining project files are **Apache-2.0**, copyright 2011–2019 Canonical Ltd. Preserve both sets of applicable terms and notices.

[go.sum](go.sum) also records `gopkg.in/check.v1` at `v0.0.0-20161208181325-20d25e280405`, a dependency-test component with a [BSD-2-Clause license](https://github.com/go-check/check/blob/20d25e280405/LICENSE), copyright 2010–2013 Gustavo Niemeyer. Checksums and `go.mod`-only entries for other versions/modules are not proof that their code is linked into a binary. Resolve the actual dependency graph for each shipped artifact, including platform-specific code and tools; this table is not a transitive release SBOM.

Go itself, its runtime/standard library, and the separately downloaded linter have their own distributions and notices. The linter version is selected by [.golangci-version](.golangci-version); it is a development tool, not a `go.mod` runtime dependency. If shipping a toolchain or tool bundle, inventory its exact contents separately.

## Python dependencies and package exceptions

[tests/cocotb/requirements.txt](tests/cocotb/requirements.txt) pins the two simulation packages. The optional [vfio-user/Dockerfile](vfio-user/Dockerfile) also explicitly installs Meson and tomli. These are development/build dependencies, not prerequisites for the portable Go tests.

| Component | Requirement | License evidence and attribution |
| --- | --- | --- |
| `cocotb` | `==2.0.1` | [BSD-3-Clause](https://github.com/cocotb/cocotb/blob/v2.0.1/LICENSE), copyright cocotb contributors, Potential Ventures Ltd (2013), and SolarFlare Communications Inc (2013). Vendored exceptions below still apply. |
| `find_libpython` | `==0.5.1` | [MIT](https://github.com/ktbarrett/find_libpython/blob/v0.5.1/LICENSE), copyright Takafumi Arakaki (2018) and Kaleb Barrett. |
| `meson` | `>=1.8,<1.9` in the Dockerfile | [Apache-2.0 in 1.8.5](https://github.com/mesonbuild/meson/blob/1.8.5/COPYING). The resolved patch and distribution are not pinned by this range; review the version actually installed. |
| `tomli` | Unpinned in the Dockerfile | [MIT in 2.2.1](https://github.com/hukkin/tomli/blob/2.2.1/LICENSE), copyright 2021 Taneli Hukkinen. This is version-specific evidence, not a guarantee about whichever version a future build resolves. |

Cocotb's [vendored-header inventory](https://github.com/cocotb/cocotb/blob/v2.0.1/src/cocotb/_vendor/README.md) expressly warns that third-party files can differ from its root license:

- Tcl headers carry their own [Tcl `license.terms`](https://github.com/cocotb/cocotb/blob/v2.0.1/src/cocotb/_vendor/tcl/license.terms), including copyright and verbatim-notice retention requirements. Do not replace these with cocotb's BSD text.
- The inventory identifies `fli/mti.h` as Apache-2.0. Other FLI, VPI, and VHPI headers come from simulator/IEEE interfaces; retain and review their individual file notices rather than assigning the cocotb root license to them. This inventory does not independently clear all simulator/standard-header redistribution rights.
- [`cocotb_tools/_vendor/distutils_version.py`](https://github.com/cocotb/cocotb/blob/v2.0.1/src/cocotb_tools/_vendor/distutils_version.py) retains Python Software Foundation copyright as well as cocotb contributor attribution and declares `BSD-3-Clause`. Preserve those file notices.

Python, pip, virtualenv contents, source-build helpers such as setuptools/wheel, and any transitively installed packages have separate terms. Review the actual wheel/source distribution and environment if redistributing them; the direct requirements list does not inventory a complete Python environment.

## FPGA submodule and IP

[.gitmodules](.gitmodules) selects `https://github.com/sercanarga/pcileech-fpga.git` at `lib/pcileech-fpga`; its local source baseline for this inventory is **`5dd80af05acfeb256438ccda80421c8d6658927e`**. It is a fork of the separately credited [ufrisk/pcileech-fpga](https://github.com/ufrisk/pcileech-fpga) project. Review changes to the pinned gitlink and update this inventory together. The fork is not uniformly “unlicensed,” MIT, Unlicense, or PolyForm.

| Component / local evidence | Observed status | Distribution boundary |
| --- | --- | --- |
| Published board source in `EnigmaX1`, `GBOX`, `PCIeSquirrel`, `ScreamerM2`, `ZDMA`, `ac701_ft601`, `acorn_ft2232h`, `pciescreamer`, `NeTV2`, and `sp605_ft601` | Each board's `readme.md` declares published source MIT, while separately identifying proprietary IP. Many source headers credit Ulf Frisk. | Preserve original attributions and applicable MIT text. Board-level statements are not authority to relicense the vendor/netlist exceptions below. |
| SP605 source, e.g. [pcileech_fifo.v](lib/pcileech-fpga/sp605_ft601/pcileech_fifo.v), `pcileech_fifo_ram.v`, `pcileech_mux.v`, `pcileech_pcie.v`, `pcileech_top.v` | Contains explicit MIT text and copyright 2017 Ulf Frisk. | Retain the per-file copyright, permission notice, and disclaimer. |
| [CaptainDMA](lib/pcileech-fpga/CaptainDMA/readme.md) board variants | The local board README does not supply the explicit MIT declaration present in the other board READMEs; sampled source headers credit Ulf Frisk without a license grant. No standalone submodule-root license text is present. | Scope of permission for these fork files/modifications remains **unverified**. Do not infer permission from another board's README or the parent project's license; obtain authoritative clarification before redistribution. |
| AMD/Xilinx IP configuration across board `ip/` directories (`.xci`) and SP605 `ipcore_dir/` (`.xco`) | Configurations reference vendor cores, including PCIe, FIFO, block memory, clocking, and SP605 MIG. [SP605 PCIe configuration](lib/pcileech-fpga/sp605_ft601/ipcore_dir/s6_pcie_v2_4.xco) identifies Xilinx CORE Generator 14.7. Board READMEs identify the Xilinx CORE LICENSE AGREEMENT for completed cores. | Configuration files do not establish rights to redistribute generated IP, simulation models, or bitstreams. Review the actual core/device/version entitlement and vendor terms separately. |
| [GBOX/src/pcileech_com_e.v](lib/pcileech-fpga/GBOX/src/pcileech_com_e.v) and [ZDMA/100T/src/pcileech_com_e.v](lib/pcileech-fpga/ZDMA/100T/src/pcileech_com_e.v) | Checked-in Vivado-generated netlists have Xilinx/AMD “All Rights Reserved” headers and vendor core-generation metadata (including FIFO/SelectIO or ECC). | These are concrete per-file exceptions requiring vendor-rights review, not evidence of a blanket MIT grant. Claims in older board READMEs that no proprietary IP is present cannot alone clear these files. |
| [NeTV2/ip/FC1003_RMII.edn](lib/pcileech-fpga/NeTV2/ip/FC1003_RMII.edn) | A checked-in EDIF netlist. [NeTV2/readme.md](lib/pcileech-fpga/NeTV2/readme.md) identifies an fpga-cores.com Ethernet UDP core and says noncommercial use is allowed but commercial use requires a separate license; [build.md](lib/pcileech-fpga/NeTV2/build.md) repeats that restriction. | This file is present despite the README's broad “no ... proprietary IP” statement. The full controlling vendor agreement and redistribution rights are **not established here**. Do not treat it as MIT or assume the project's noncommercial license supplies the vendor's permission. |
| `sp605_ft601/pcileech.cfi` and other generated/vendor artifacts | The CFI file carries Xilinx copyright 1995–2013; artifact-specific notices may apply. | Review artifacts individually. A file being tracked, or generated from tracked input, is not a license grant. |

Local board declarations can be read in, for example, [PCIeSquirrel/readme.md](lib/pcileech-fpga/PCIeSquirrel/readme.md), [GBOX/readme.md](lib/pcileech-fpga/GBOX/readme.md), and [sp605_ft601/readme.md](lib/pcileech-fpga/sp605_ft601/readme.md). Source availability and a no-charge vendor tool download are not substitutes for checking applicable license terms. This document does not grant additional rights over any fork modification, externally linked image, vendor IP, or generated output.

## External native and VM components

The optional native/VM configuration references libvfio-user, json-c, OpenSSL, cmocka, QEMU, Linux kernel/modules, BusyBox, GLib, pixman, and distribution build/runtime packages in [vfio-user/Makefile](vfio-user/Makefile) and its [Dockerfile](vfio-user/Dockerfile). They are separate components, not relicensed by the project. The Dockerfile uses QEMU 10.1.1 but an unpinned libvfio-user checkout and distribution packages. Their complete resolved licenses, source-offer obligations, and transitive contents are **not inventoried or cleared here**. A container, VM image, or native binary release needs an artifact-specific review of these exact packages and linked libraries.

## Before distributing a release

- Identify the exact Go dependency graph, platform-specific inputs, Python distributions, submodule commit, copied source/templates, generated IP, and any bundled tools/container/guest contents. Review additions and changes rather than assuming this component-level inventory is exhaustive.
- Include required license texts, copyright/disclaimer notices, and upstream NOTICE contents where applicable. Preserve applicable per-file notices. Links in this inventory alone do not satisfy every redistribution requirement.
- Obtain authoritative permission for the unresolved fork/vendor material, including CaptainDMA scope, the checked-in generated netlists, and the NeTV2 core, or exclude it from the release. A successful build or public download is not evidence of permission.
- Check proprietary core and tool entitlements for the intended use and distribution, and satisfy any source/source-offer requirements of bundled external software. Do not presume source and bitstream redistribution have identical terms.
- Update this inventory when manifests, submodule revisions, vendor inputs, or release contents change. Escalate unclear rights to the rights holder or qualified legal review; do not silently assign the top-level license.
