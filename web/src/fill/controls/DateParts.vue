<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatDate, toLocalDigits } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { fromIso, toDate, today, toIso } from '@/ui/use/dates';
import { type CalendarName, fromOrdinary, monthNamesOf, monthsOf, toOrdinary, yearsOf } from '../calendars';
import { useFill } from '../context';
import { readNumber } from '../typed';
import { t } from '../wording';

// A date in parts, in any calendar: day, month and year, or only the last two or the last. As text it is
// `2026-12-26` in the ordinary calendar once it is whole, and `1433/9/` in its own calendar until then.
const props = defineProps<{ text: string; calendar: CalendarName; parts: 'day' | 'month' | 'year' }>();
const emit = defineEmits<{ put: [text: string] }>();
defineOptions({ inheritAttrs: false });

const fill = useFill();
const year = ref('');
/** The month by its name, because in some calendars its place changes with the year. */
const month = ref(0);
const day = ref(0);

const readYear = (text: string): number | null => {
    const read = readNumber(text, true);
    if (!('value' in read) || read.value === null) return null;
    const [first, last] = yearsOf(props.calendar);
    return read.value >= first && read.value <= last ? read.value : null;
};
const nowIso = toIso(today());
const thisYear = computed(() => fromOrdinary(props.calendar, nowIso)?.year ?? today().y);
const months = computed(() => {
    const own = readYear(year.value);
    const y = own ?? thisYear.value;
    const names = monthNamesOf(props.calendar, y, fill.speech.value.lang);
    // Before the year is known, 29 February can be chosen: six years have a leap year among them.
    const years = own === null ? Array.from({ length: 6 }, (_, i) => y - i) : [y];
    const all = years.flatMap((one) => monthsOf(props.calendar, one));
    return monthsOf(props.calendar, y).map((m, i) => ({
        name: m.name,
        days: Math.max(...all.filter((other) => other.name === m.name).map((other) => other.days)),
        place: i + 1,
        label: names[i] ?? '',
    }));
});
const chosen = computed(() => months.value.find((m) => m.name === month.value));
const days = computed(() =>
    Array.from({ length: chosen.value?.days ?? 32 }, (_, i) => ({
        value: i + 1,
        label: toLocalDigits(String(i + 1)),
    })),
);
const ordinary = computed(() => (fromIso(props.text) ? props.text : null));

function read() {
    const own = ordinary.value && fromOrdinary(props.calendar, ordinary.value);
    if (own) {
        year.value = toLocalDigits(String(own.year));
        month.value = monthsOf(props.calendar, own.year)[own.month - 1]?.name ?? 0;
        day.value = own.day;
    } else {
        const [y = '', m, d] = props.text.split('/');
        year.value = y;
        month.value = Number(m) || 0;
        day.value = Number(d) || 0;
    }
}
watch(() => [props.text, props.calendar], read, { immediate: true });

function tell() {
    const y = readYear(year.value);
    const m = props.parts === 'year' ? 1 : (chosen.value?.place ?? 0);
    const d = props.parts === 'day' ? day.value : 1;
    if (year.value.trim() === '' && month.value === 0 && day.value === 0) return emit('put', '');
    const iso = y === null ? null : toOrdinary(props.calendar, { year: y, month: m, day: d });
    emit('put', iso ?? `${year.value.trim()}/${month.value || ''}/${day.value || ''}`);
}

/** A day that the month does not have is left out, so that it is chosen again. */
function settle() {
    if (chosen.value && day.value > chosen.value.days) day.value = 0;
    tell();
}

function setMonth(name: number | undefined) {
    month.value = name ?? 0;
    settle();
}

function setDay(d: number | undefined) {
    day.value = d ?? 0;
    tell();
}

function now() {
    const own = fromOrdinary(props.calendar, nowIso);
    if (!own) return;
    const first = { ...own, month: props.parts === 'year' ? 1 : own.month, day: 1 };
    emit('put', props.parts === 'day' ? nowIso : (toOrdinary(props.calendar, first) ?? ''));
}
</script>

<template>
    <div>
        <div class="fill-parts" role="group" v-bind="$attrs">
            <Select
                v-if="parts === 'day'"
                class="ui-num"
                :label="t('day')"
                :options="days"
                placeholder="–"
                :model-value="day || undefined"
                @update:model-value="setDay"
            />
            <div v-if="parts !== 'year'" class="fill-part-month">
                <Select
                    :label="common('month')"
                    :options="months.map((m) => ({ value: m.name, label: m.label }))"
                    placeholder="–"
                    :model-value="month || undefined"
                    @update:model-value="setMonth"
                />
            </div>
            <TextField
                v-model="year"
                class="ui-num"
                inputmode="numeric"
                autocomplete="off"
                maxlength="4"
                :label="common('year')"
                placeholder="–"
                @change="fill.afterPress(settle)"
            />
            <Button kind="text" @click="now">{{
                parts === 'day' ? common('today') : t(`this_${parts}`)
            }}</Button>
        </div>
        <p v-if="ordinary && (calendar !== 'gregorian' || parts === 'day')" class="ui-field-note">
            <template v-if="calendar !== 'gregorian'">{{ t('ordinary_date') }}</template>
            {{ formatDate(toDate(fromIso(ordinary)!), 'full') }}
        </p>
    </div>
</template>

<style>
.fill-parts {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--kds-space-12);
}

.fill-parts > .ui-field {
    flex: 0 1 6rem;
}

.fill-part-month {
    flex: 1 1 9rem;
    max-inline-size: 14rem;
}
</style>
