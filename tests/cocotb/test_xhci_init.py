import json
from pathlib import Path

import cocotb

from test_helpers import read_bar, reset, write_bar


INIT_SEQUENCE = Path(__file__).resolve().parents[2] / "testdata" / "xhci_init.json"
PORTSC1 = 0x420
COMPLETION_TIMEOUT_CYCLES = 256
STATUS_POLL_LIMIT = 50


async def expect_register(dut, checkpoint, tag):
    offset = checkpoint["offset"]
    mask = checkpoint["mask"]
    expected = checkpoint["value"]
    context = f"{checkpoint['step']} {checkpoint['register']} BAR0+{offset:#06x}"
    expectation = f"expected {expected:#010x} with mask {mask:#010x}"
    last = None
    for poll in range(1, STATUS_POLL_LIMIT + 1):
        value = await read_bar(dut, offset, tag=tag, timeout=COMPLETION_TIMEOUT_CYCLES)
        if value is None:
            previous = "none" if last is None else f"{last:#010x}"
            raise AssertionError(
                f"{context}: no completion within {COMPLETION_TIMEOUT_CYCLES} cycles "
                f"on poll {poll}; {expectation}, last value {previous}"
            )
        if value & mask == expected:
            return
        last = value
    raise AssertionError(
        f"{context}: {expectation} after {STATUS_POLL_LIMIT} polls, last value {last:#010x}"
    )


@cocotb.test()
async def test_xhci_capability_reads(dut):
    await reset(dut)
    for offset, name in [(0x00, "CAPLENGTH"), (0x04, "HCSPARAMS1"), (0x10, "HCCPARAMS1"),
                         (0x14, "DBOFF"), (0x18, "RTSOFF")]:
        value = await read_bar(dut, offset, tag=10)
        assert value is not None, f"no completion for {name}"


@cocotb.test()
async def test_xhci_portsc_read(dut):
    await reset(dut)
    value = await read_bar(dut, PORTSC1, tag=30)
    assert value is not None, "PORTSC1 no completion"


@cocotb.test()
async def test_xhci_register_init(dut):
    sequence = json.loads(INIT_SEQUENCE.read_text(encoding="utf-8"))
    assert sequence, f"empty xHCI initialization sequence in {INIT_SEQUENCE}"
    await reset(dut)
    for tag, checkpoint in enumerate(sequence, start=1):
        if "mask" in checkpoint:
            await expect_register(dut, checkpoint, tag)
        else:
            await write_bar(dut, checkpoint["offset"], checkpoint["value"])
    value = await read_bar(dut, PORTSC1, tag=53)
    assert value is not None, "PORTSC1 no completion after register initialization"
