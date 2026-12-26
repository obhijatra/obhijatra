<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import type { DeviceOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { useSubmit } from '../../form';
import { deviceName } from '../../devices';
import { d } from './words';

// Cuts a device off and asks what happens to records that it still sends. For one that is cut off
// already, only that choice can change. Mounted while it is on screen.
const props = defineProps<{ device: DeviceOut; save: (refuse: boolean) => Promise<unknown> }>();
const emit = defineEmits<{ close: []; done: [] }>();
const open = ref(true);
watch(open, () => emit('close'));
const id = useId();

const active = computed(() => props.device.status === 'active');
const refuse = ref(props.device.refuse_records);
const form = useSubmit([], async () => {
    await props.save(refuse.value);
    emit('done');
});
</script>

<template>
    <Dialog
        v-model:open="open"
        :title="active ? d('disconnect_title', { device: deviceName(device) }) : d('late')"
        :firm="form.busy"
    >
        <form :id="id" class="ui-stack-l" novalidate @submit.prevent="form.submit">
            <template v-if="active">
                <p>{{ d('disconnect_what', { name: device.person_name }) }}</p>
                <Banner v-if="device.report.unsent" tone="warning">
                    {{ d('disconnect_unsent', { n: device.report.unsent }) }}
                </Banner>
            </template>
            <RadioGroup
                v-model="refuse"
                :label="d('late')"
                :hide-label="!active"
                :options="[
                    { value: false, label: d('late_hold') },
                    { value: true, label: d('late_refuse'), hint: d('late_refuse_hint') },
                ]"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="form.busy" @click="close">{{ common('cancel') }}</Button>
            <Button :kind="active ? 'danger' : 'filled'" type="submit" :form="id" :busy="form.busy">
                {{ active ? d('disconnect') : common('save') }}
            </Button>
        </template>
    </Dialog>
</template>
