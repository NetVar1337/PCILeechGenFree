#include <stdarg.h>
#include <stddef.h>
#include <setjmp.h>
#include <inttypes.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include <cmocka.h>
#include <json-c/json.h>

#include "device_behavior.h"
#include "device_model.h"
#include "fixture_path.h"

struct ethernet_host {
    uint8_t memory[0x10000];
    unsigned irqs;
};

static int load_fixture_model(const char *name, struct device_model **model,
                              char *err, size_t err_len)
{
    char path[PATH_MAX];

    if (vfio_test_fixture_path(path, name) < 0)
        return -1;
    return device_model_load(path, model, err, err_len);
}

static int ethernet_dma_read(void *opaque, uint64_t address, void *data, size_t length)
{
    struct ethernet_host *host = opaque;
    if (address > sizeof(host->memory) || length > sizeof(host->memory) - address) return -1;
    memcpy(data, host->memory + address, length);
    return 0;
}

static int ethernet_dma_write(void *opaque, uint64_t address, const void *data, size_t length)
{
    struct ethernet_host *host = opaque;
    if (address > sizeof(host->memory) || length > sizeof(host->memory) - address) return -1;
    memcpy(host->memory + address, data, length);
    return 0;
}

static int ethernet_irq(void *opaque, unsigned vector)
{
    struct ethernet_host *host = opaque;
    assert_int_equal(vector, 0);
    host->irqs++;
    return 0;
}


static uint32_t read32(struct device_behavior *behavior, uint64_t offset)
{
    uint32_t value = 0;

    assert_int_equal(behavior->read(behavior->state, 0, offset, &value, 4), 4);
    return value;
}


static void ahci_reset_self_clears(void **state)
{
    struct device_model *model = NULL;
    struct device_behavior behavior = {0};
    char err[256] = {0};
    uint32_t ghc;

    (void)state;
    assert_int_equal(load_fixture_model("sata", &model, err, sizeof(err)), 0);
    assert_int_equal(behavior_ahci_create(model, &behavior, err, sizeof(err)), 0);
    uint32_t value = 0;
    assert_int_equal(behavior.read(behavior.state, 5, 0x0c, &value, 4), 4);
    assert_int_equal(value, 1);
    ghc = 0x80000001;
    assert_int_equal(behavior.write(behavior.state, 5, 0x04, &ghc, 4), 4);
    assert_int_equal(behavior.read(behavior.state, 5, 0x04, &value, 4), 4);
    assert_int_equal(value & 1, 0);
    behavior.destroy(behavior.state);
    device_model_free(model);
}


static struct json_object *require_field(struct json_object *checkpoint, const char *name,
                                         enum json_type type)
{
    struct json_object *field = NULL;

    assert_true(json_object_object_get_ex(checkpoint, name, &field));
    assert_true(json_object_is_type(field, type));
    return field;
}


static void xhci_init_checkpoint(struct device_behavior *behavior, struct json_object *checkpoint)
{
    const char *step = json_object_get_string(require_field(checkpoint, "step", json_type_string));
    const char *reg = json_object_get_string(require_field(checkpoint, "register", json_type_string));
    uint64_t offset = json_object_get_uint64(require_field(checkpoint, "offset", json_type_int));
    uint32_t expected = (uint32_t)json_object_get_uint64(require_field(checkpoint, "value", json_type_int));
    struct json_object *mask_field = NULL;
    uint32_t actual = 0;
    ssize_t transferred;

    if (!json_object_object_get_ex(checkpoint, "mask", &mask_field)) {
        transferred = behavior->write(behavior->state, 0, offset, &expected, sizeof(expected));
        if (transferred != (ssize_t)sizeof(expected))
            fail_msg("%s %s BAR0+0x%04" PRIx64 ": write of 0x%08" PRIx32 " returned %" PRIdMAX,
                     step, reg, offset, expected, (intmax_t)transferred);
        return;
    }

    assert_true(json_object_is_type(mask_field, json_type_int));
    uint32_t mask = (uint32_t)json_object_get_uint64(mask_field);
    transferred = behavior->read(behavior->state, 0, offset, &actual, sizeof(actual));
    if (transferred != (ssize_t)sizeof(actual))
        fail_msg("%s %s BAR0+0x%04" PRIx64 ": read returned %" PRIdMAX " on poll 1; "
                 "expected 0x%08" PRIx32 " with mask 0x%08" PRIx32,
                 step, reg, offset, (intmax_t)transferred, expected, mask);
    if ((actual & mask) != expected)
        fail_msg("%s %s BAR0+0x%04" PRIx64 ": expected 0x%08" PRIx32 " with mask 0x%08" PRIx32
                 " after 1 poll, last value 0x%08" PRIx32,
                 step, reg, offset, expected, mask, actual);
}


static void xhci_register_init(void **state)
{
    struct device_model *model = NULL;
    struct device_behavior behavior = {0};
    char err[256] = {0};
    struct json_object *sequence;
    size_t count;

    (void)state;
    sequence = json_object_from_file(XHCI_INIT_SEQUENCE);
    if (sequence == NULL)
        fail_msg("cannot read %s: %s", XHCI_INIT_SEQUENCE, json_util_get_last_err());
    assert_true(json_object_is_type(sequence, json_type_array));
    count = json_object_array_length(sequence);
    assert_true(count > 0);
    assert_int_equal(load_fixture_model("xhci", &model, err, sizeof(err)), 0);
    assert_int_equal(behavior_xhci_create(model, &behavior, err, sizeof(err)), 0);
    assert_int_equal(read32(&behavior, 0x00), 0x01100020);
    for (size_t index = 0; index < count; index++)
        xhci_init_checkpoint(&behavior, json_object_array_get_idx(sequence, index));
    assert_int_equal(read32(&behavior, 0x10), 0x00100001);
    assert_int_equal(read32(&behavior, 0x40), 2);
    behavior.destroy(behavior.state);
    device_model_free(model);
    json_object_put(sequence);
}


static void ethernet_link_status_and_reset(void **state)
{
    struct device_model *model = NULL;
    struct device_behavior behavior = {0};
    char err[256] = {0};
    uint32_t value;
    uint32_t command = 0x10000000;

    (void)state;
    assert_int_equal(load_fixture_model("ethernet", &model, err, sizeof(err)), 0);
    assert_int_equal(behavior_ethernet_create(model, &behavior, err, sizeof(err)), 0);
    assert_int_equal(behavior.read(behavior.state, 0, 0x08, &value, 4), 4);
    assert_int_equal(value, 0x80080783); /* Intel STATUS reset value */
    command = (1u << 26) | (1u << 21);
    assert_int_equal(behavior.write(behavior.state, 0, 0x20, &command, 4), 4);
    assert_int_equal(behavior.read(behavior.state, 0, 0x20, &value, 4), 4);
    assert_true((value & 0x10000000u) != 0);
    command = 0x10000000;
    assert_int_equal(behavior.write(behavior.state, 0, 0x34, &command, 4), 4);
    assert_int_equal(behavior.read(behavior.state, 0, 0x34, &value, 4), 4);
    assert_int_equal(value, 0x0c000000);
    behavior.destroy(behavior.state);
    device_model_free(model);
}

static void ethernet_descriptor_loopback(void **state)
{
    struct device_model *model = NULL;
    struct device_behavior behavior = {0};
    struct ethernet_host host = {0};
    struct behavior_host_ops ops = {
        .opaque = &host, .dma_read = ethernet_dma_read,
        .dma_write = ethernet_dma_write, .irq = ethernet_irq,
    };
    char err[256] = {0};
    uint32_t base;
    uint32_t value;
    uint8_t tx_desc[16] = {0};
    uint8_t rx_desc[16] = {0};
    uint64_t tx_buffer = 0x3000;
    uint64_t rx_buffer = 0x4000;
    uint16_t packet_len = 4;

    (void)state;
    assert_int_equal(load_fixture_model("ethernet", &model, err, sizeof(err)), 0);
    assert_int_equal(behavior_ethernet_create(model, &behavior, err, sizeof(err)), 0);
    assert_int_equal(behavior.bind_host(behavior.state, &ops), 0);
    base = 0x1000;
    assert_int_equal(behavior.write(behavior.state, 0, 0x0280, &base, 4), 4);
    base = 0x2000;
    assert_int_equal(behavior.write(behavior.state, 0, 0x0380, &base, 4), 4);
    value = 16;
    assert_int_equal(behavior.write(behavior.state, 0, 0x0288, &value, 4), 4);
    assert_int_equal(behavior.write(behavior.state, 0, 0x0388, &value, 4), 4);
    memcpy(tx_desc, &tx_buffer, sizeof(tx_buffer));
    memcpy(tx_desc + 8, &packet_len, sizeof(packet_len));
    memcpy(rx_desc, &rx_buffer, sizeof(rx_buffer));
    memcpy(host.memory + 0x2000, tx_desc, sizeof(tx_desc));
    memcpy(host.memory + 0x1000, rx_desc, sizeof(rx_desc));
    memcpy(host.memory + 0x3000, "PING", 4);
    value = 1u << 7;
    assert_int_equal(behavior.write(behavior.state, 0, 0x00d0, &value, 4), 4);
    value = 1;
    assert_int_equal(behavior.write(behavior.state, 0, 0x3818, &value, 4), 4);
    assert_memory_equal(host.memory + 0x4000, "PING", 4);
    assert_int_equal(host.irqs, 1);
    assert_int_equal(behavior.read(behavior.state, 0, 0x2818, &value, 4), 4);
    assert_int_equal(value, 0);
    behavior.destroy(behavior.state);
    device_model_free(model);
}


int main(void)
{
    const struct CMUnitTest tests[] = {
        cmocka_unit_test(ahci_reset_self_clears),
        cmocka_unit_test(xhci_register_init),
        cmocka_unit_test(ethernet_link_status_and_reset),
        cmocka_unit_test(ethernet_descriptor_loopback),
    };

    return cmocka_run_group_tests(tests, NULL, NULL);
}
