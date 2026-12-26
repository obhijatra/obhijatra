<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatDate, formatTime } from '@/lib/i18n/format';
import { fromIso, toDate, toIso } from '@/ui/use/dates';
import { calendarOf, partsOf } from '../calendars';
import { type Reading, readDay, readTime } from '../typed';
import { t } from '../wording';
import { type ControlProps, groupAttrs, useTyped } from './control';
import DateInput from './DateInput.vue';
import DateParts from './DateParts.vue';
import TimeInput from './TimeInput.vue';

// Dates, times, and both together. Both are one text with a line for each, so that half an answer is kept too.
const props = defineProps<ControlProps<'date' | 'time' | 'datetime'>>();

const calendar = computed(() => calendarOf(props.question.appearance));
const parts = computed(() => partsOf(props.question.appearance));
const inParts = computed(() => props.question.appearance.date !== null || calendar.value !== 'gregorian');
const { type } = props.question;

function readDate(text: string): Reading<string> {
    if (text.trim() === '') return { value: null };
    const day = inParts.value ? fromIso(text) : readDay(text);
    if (day) return { value: toIso(day) };
    return { wrong: inParts.value ? 'date_half' : 'date_unclear' };
}

function readBoth(text: string): Reading<string> {
    const [first = '', second = ''] = text.split('\n');
    const date = readDate(first);
    const time = readTime(second);
    if ('wrong' in date) return date;
    if ('wrong' in time) return time;
    if (date.value === null && time.value === null) return { value: null };
    if (date.value === null || time.value === null) return { wrong: 'datetime_half' };
    return { value: `${date.value}T${time.value}` };
}

const showDate = (iso: string) => (inParts.value ? iso : formatDate(toDate(fromIso(iso)!)));

/** What the record holds may carry another offset; people see their own clock. */
function showBoth(value: string): string {
    const at = new Date(value);
    const day = toIso({ y: at.getFullYear(), m: at.getMonth() + 1, d: at.getDate() });
    return `${showDate(day)}\n${formatTime(at)}`;
}

const field = useTyped(
    () => props.question,
    type === 'date' ? readDate : type === 'time' ? readTime : readBoth,
    type === 'date'
        ? showDate
        : type === 'time'
          ? (value) => formatTime(new Date(`2000-01-01T${value.slice(0, 8)}`))
          : showBoth,
);
const lines = computed(() => field.text.value.split('\n'));
const line = (i: number, text: string) => {
    if (type !== 'datetime') return text;
    return i === 0 ? `${text}\n${lines.value[1] ?? ''}` : `${lines.value[0] ?? ''}\n${text}`;
};
/** Two empty lines are no answer. */
const whole = (text: string) => (text.trim() === '' ? '' : text);
const typing = (i: number, text: string) => field.typing(whole(line(i, text)));
const put = (i: number, text: string) => field.put(whole(line(i, text)));
const names = (i: number) =>
    type === 'datetime'
        ? { ...props.attrs, 'aria-labelledby': `${props.attrs['aria-labelledby']} ${props.question.id}-${i}` }
        : props.attrs;
</script>

<template>
    <div class="fill-when" v-bind="type === 'datetime' ? groupAttrs(attrs) : {}">
        <div v-if="type !== 'time'">
            <p v-if="type === 'datetime'" :id="`${question.id}-0`" class="ui-label">{{ t('date') }}</p>
            <DateParts
                v-if="inParts"
                v-bind="groupAttrs(attrs)"
                :text="lines[0] ?? ''"
                :calendar="calendar"
                :parts="parts"
                @put="put(0, $event)"
            />
            <DateInput
                v-else
                v-bind="names(0)"
                :text="lines[0] ?? ''"
                @typing="typing(0, $event)"
                @put="put(0, $event)"
                @leave="field.leave"
            />
        </div>
        <div v-if="type !== 'date'">
            <p v-if="type === 'datetime'" :id="`${question.id}-1`" class="ui-label">{{ t('time') }}</p>
            <TimeInput
                v-bind="names(1)"
                :text="lines[type === 'time' ? 0 : 1] ?? ''"
                @typing="typing(1, $event)"
                @put="put(1, $event)"
                @leave="field.leave"
            />
        </div>
    </div>
</template>

<style>
.fill-when {
    display: grid;
    gap: var(--kds-space-16);
}

.fill-when .ui-label {
    margin-block-end: 6px;
}
</style>
