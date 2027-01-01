<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { formatTime } from '@/lib/i18n';
import DateField from '@/ui/DateField.vue';
import Field from '@/ui/Field.vue';
import TextField from '@/ui/TextField.vue';
import { toIso } from '@/ui/use/dates';
import { readTime } from '@/fill/typed';
import { t } from '../words';

// A moment, as a day and a time by the clock of this computer. 0 is none, and −1 is one that cannot be read.
const props = withDefaults(
    defineProps<{
        label: string;
        hint?: string | undefined;
        error?: string | undefined;
        /** Says beside the label that it may stay empty. */
        optional?: boolean;
        /** The time that stands there first when somebody chooses a day, as 9:00. */
        usual: string;
    }>(),
    { optional: true },
);
const model = defineModel<number>({ required: true });
const day = ref<string | null>(null);
const time = ref('');

function read(): number {
    if (!day.value) return 0;
    const at = readTime(time.value);
    if (!('value' in at) || !at.value) return -1;
    // Without a time zone, so it is taken as the time at this place.
    return new Date(`${day.value}T${at.value}`).getTime();
}
watch(
    model,
    (ms) => {
        if (ms === read()) return;
        const at = new Date(ms);
        day.value = ms > 0 ? toIso({ y: at.getFullYear(), m: at.getMonth() + 1, d: at.getDate() }) : null;
        time.value = ms > 0 ? formatTime(at) : '';
    },
    { immediate: true },
);
function changed(what: { day?: string | null; time?: string }) {
    if (what.day !== undefined) {
        if (what.day && !time.value) time.value = formatTime(new Date(`2000-01-01T${props.usual}`));
        if (!what.day) time.value = '';
        day.value = what.day;
    }
    if (what.time !== undefined) time.value = what.time;
    model.value = read();
}
</script>

<template>
    <Field :label="label" group="group" :optional="optional" :hint="hint" :error="error">
        <div class="c-row">
            <DateField :label="t('day')" :model-value="day" @update:model-value="changed({ day: $event })" />
            <TextField
                v-if="day"
                width="s"
                autocomplete="off"
                :label="t('time')"
                :model-value="time"
                @update:model-value="changed({ time: $event })"
            />
        </div>
    </Field>
</template>
