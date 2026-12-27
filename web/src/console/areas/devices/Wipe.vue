<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useId, watch } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import type { DeviceOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import TextField from '@/ui/TextField.vue';
import { useSubmit } from '../../form';
import { deviceName } from '../../devices';
import { d } from './words';

// Orders the device to delete what it keeps, after saying what is lost. Mounted while it is on screen.
const props = defineProps<{
    device: DeviceOut;
    attempt: Attempt;
    save: (records: 'send' | 'drop', attempt: Attempt) => Promise<unknown>;
}>();
const emit = defineEmits<{ close: []; done: [] }>();
const open = ref(true);
watch(open, () => emit('close'));
const id = useId();

const records = ref<'send' | 'drop'>(props.device.refuse_records ? 'drop' : 'send');
const typed = ref('');
const same = () => typed.value.trim().normalize('NFC') === props.device.person_name.trim().normalize('NFC');
const form = useSubmit(
    ['typed'],
    async (attempt) => {
        await props.save(records.value, attempt);
        emit('done');
    },
    () => ({ typed: same() ? undefined : common('type_mismatch') }),
    props.attempt,
);
</script>

<template>
    <Dialog
        v-model:open="open"
        :title="d('wipe_title', { device: deviceName(device), name: device.person_name })"
        :firm="form.busy"
    >
        <form :id="id" class="ui-stack-l" novalidate @submit.prevent="form.submit">
            <p>{{ d('wipe_what', { name: device.person_name, drafts: device.report.drafts }) }}</p>
            <p v-if="device.refuse_records">{{ d('wipe_refused') }}</p>
            <RadioGroup
                v-else
                v-model="records"
                :label="d('wipe_records', { n: device.report.unsent })"
                :options="[
                    { value: 'send', label: d('wipe_send'), hint: d('wipe_send_hint') },
                    { value: 'drop', label: d('wipe_drop'), hint: d('wipe_drop_hint') },
                ]"
            />
            <TextField
                v-model="typed"
                autocomplete="off"
                :label="common('type_to_confirm', { text: device.person_name })"
                :error="form.errors['typed']"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="form.busy" @click="close">{{ common('cancel') }}</Button>
            <Button kind="danger" type="submit" :form="id" :busy="form.busy">{{ d('wipe') }}</Button>
        </template>
    </Dialog>
</template>
