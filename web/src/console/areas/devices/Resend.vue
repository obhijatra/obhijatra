<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useId, watch } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import DateField from '@/ui/DateField.vue';
import Dialog from '@/ui/Dialog.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { today, toIso } from '@/ui/use/dates';
import { useSubmit } from '../../form';
import { d } from './words';

// Asks the device to send its records once more. Mounted while it is on screen.
const props = defineProps<{
    attempt: Attempt;
    save: (since: number, attempt: Attempt) => Promise<unknown>;
}>();
const emit = defineEmits<{ close: []; done: [] }>();
const open = ref(true);
watch(open, () => emit('close'));
const id = useId();

const all = ref(true);
const day = ref<string | null>(null);
const form = useSubmit(
    ['day'],
    async (attempt) => {
        // The day begins at midnight where the office is.
        await props.save(all.value ? 0 : new Date(`${day.value}T00:00`).getTime(), attempt);
        emit('done');
    },
    () => ({ day: all.value || day.value ? undefined : d('resend_day_needed') }),
    props.attempt,
);
</script>

<template>
    <Dialog v-model:open="open" :title="d('resend_title')" :firm="form.busy">
        <form :id="id" class="ui-stack-l" novalidate @submit.prevent="form.submit">
            <p>{{ d('resend_text') }}</p>
            <RadioGroup
                v-model="all"
                :label="d('resend_which')"
                :options="[
                    { value: true, label: d('resend_all') },
                    { value: false, label: d('resend_since') },
                ]"
            />
            <DateField
                v-if="!all"
                v-model="day"
                :label="d('resend_day')"
                :max="toIso(today())"
                :error="form.errors['day']"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="form.busy" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" :form="id" :busy="form.busy">{{ d('resend_do') }}</Button>
        </template>
    </Dialog>
</template>
