<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatDate, toLocalDigits } from '@/lib/i18n/format';
import { locale } from '@/lib/i18n/locale';
import IconButton from './IconButton.vue';
import { iconChevronLeft, iconChevronRight } from './icons/icons';
import {
    addDays,
    addMonths,
    type Day,
    daysInMonth,
    fromIso,
    monthNames,
    toDate,
    today,
    toIso,
    weekday,
} from './use/dates';

// One month as a grid, inside DateField. Follows the date-picker pattern of the ARIA practices guide.
const props = defineProps<{ chosen: string | null; min?: string | undefined; max?: string | undefined }>();
const emit = defineEmits<{ choose: [iso: string] }>();

const now = today();
/** The day the keyboard is on; the month on show is its month. */
const at = ref<Day>(inside(fromIso(props.chosen) ?? now));
const grid = useTemplateRef<HTMLElement>('grid');

// The week starts on Sunday in Bangladesh and on Monday in Britain.
const weekStart = computed(() => (locale.value === 'bn' ? 0 : 1));
const names = computed(() =>
    Array.from({ length: 7 }, (_, i) => {
        const day = toDate(addDays({ y: 2024, m: 9, d: 1 }, i + weekStart.value));
        const say = (weekday: 'narrow' | 'long') =>
            new Intl.DateTimeFormat(locale.value === 'bn' ? 'bn-BD' : 'en-GB', { weekday }).format(day);
        return { short: say('narrow'), long: say('long') };
    }),
);
const months = computed(monthNames);
const years = computed(() => {
    const from = fromIso(props.min)?.y ?? now.y - 110;
    const to = fromIso(props.max)?.y ?? now.y + 20;
    return Array.from({ length: Math.max(to - from + 1, 1) }, (_, i) => from + i);
});
const weeks = computed(() => {
    const { y, m } = at.value;
    const first = { y, m, d: 1 };
    const lead = (weekday(first) - weekStart.value + 7) % 7;
    const cells: (Day | null)[] = [
        ...Array.from({ length: lead }, () => null),
        ...Array.from({ length: daysInMonth(y, m) }, (_, i) => ({ y, m, d: i + 1 })),
    ];
    while (cells.length % 7) cells.push(null);
    return Array.from({ length: cells.length / 7 }, (_, i) => cells.slice(i * 7, i * 7 + 7));
});

// Dates in this form sort the same as text and as time.
function allowed(day: Day) {
    const iso = toIso(day);
    return (!props.min || iso >= props.min) && (!props.max || iso <= props.max);
}

function inside(day: Day): Day {
    const iso = toIso(day);
    if (props.min && iso < props.min) return fromIso(props.min)!;
    if (props.max && iso > props.max) return fromIso(props.max)!;
    return day;
}

const same = (a: Day, b: Day | null) => b !== null && toIso(a) === toIso(b);

function go(day: Day, focus = false) {
    at.value = inside(day);
    if (focus) void nextTick(focusDay);
}

function focusDay() {
    grid.value?.querySelector<HTMLElement>('[tabindex="0"]')?.focus();
}

function key(e: KeyboardEvent) {
    const rtl = getComputedStyle(e.currentTarget as HTMLElement).direction === 'rtl' ? -1 : 1;
    const column = (weekday(at.value) - weekStart.value + 7) % 7;
    const steps: Record<string, () => Day> = {
        ArrowLeft: () => addDays(at.value, -rtl),
        ArrowRight: () => addDays(at.value, rtl),
        ArrowUp: () => addDays(at.value, -7),
        ArrowDown: () => addDays(at.value, 7),
        Home: () => addDays(at.value, -column),
        End: () => addDays(at.value, 6 - column),
        PageUp: () => addMonths(at.value, e.shiftKey ? -12 : -1),
        PageDown: () => addMonths(at.value, e.shiftKey ? 12 : 1),
    };
    const step = steps[e.key];
    if (!step) return;
    e.preventDefault();
    go(step(), true);
}

const canGo = (months: number) => {
    const next = addMonths(at.value, months);
    const edge = months < 0 ? { ...next, d: daysInMonth(next.y, next.m) } : { ...next, d: 1 };
    return allowed(edge);
};

defineExpose({ focus: focusDay });
</script>

<template>
    <div class="ui-calendar">
        <div class="ui-calendar-head">
            <select
                class="ui-calendar-pick"
                :aria-label="common('month')"
                :value="at.m"
                @change="go(addMonths(at, Number(($event.target as HTMLSelectElement).value) - at.m))"
            >
                <option v-for="(name, i) in months" :key="i" :value="i + 1">{{ name }}</option>
            </select>
            <select
                class="ui-calendar-pick"
                :aria-label="common('year')"
                :value="at.y"
                @change="go(addMonths(at, (Number(($event.target as HTMLSelectElement).value) - at.y) * 12))"
            >
                <option v-for="y in years" :key="y" :value="y">{{ toLocalDigits(String(y)) }}</option>
            </select>
            <span class="ui-calendar-turn">
                <IconButton
                    small
                    :icon="iconChevronLeft"
                    :label="common('month_previous')"
                    :disabled="!canGo(-1)"
                    @click="go(addMonths(at, -1))"
                />
                <IconButton
                    small
                    :icon="iconChevronRight"
                    :label="common('month_next')"
                    :disabled="!canGo(1)"
                    @click="go(addMonths(at, 1))"
                />
            </span>
        </div>
        <table ref="grid" role="grid" :aria-label="formatDate(toDate(at), 'month')" @keydown="key">
            <thead>
                <tr>
                    <th v-for="n in names" :key="n.long" scope="col" :abbr="n.long">{{ n.short }}</th>
                </tr>
            </thead>
            <tbody>
                <tr v-for="(week, i) in weeks" :key="i">
                    <td
                        v-for="(day, j) in week"
                        :key="j"
                        :aria-selected="day ? toIso(day) === chosen : undefined"
                    >
                        <button
                            v-if="day"
                            type="button"
                            :class="[
                                'ui-calendar-day ui-press',
                                {
                                    'ui-calendar-now': same(day, now),
                                    'ui-calendar-chosen': toIso(day) === chosen,
                                },
                            ]"
                            :tabindex="same(day, at) ? 0 : -1"
                            :aria-label="formatDate(toDate(day), 'full')"
                            :aria-current="same(day, now) ? 'date' : undefined"
                            :disabled="!allowed(day)"
                            @click="emit('choose', toIso(day))"
                        >
                            {{ toLocalDigits(String(day.d)) }}
                        </button>
                    </td>
                </tr>
            </tbody>
        </table>
    </div>
</template>

<style>
.ui-calendar {
    --ui-day: 2.5rem;
    inline-size: calc(7 * var(--ui-day));
}

@media (pointer: coarse) {
    .ui-calendar {
        --ui-day: 2.75rem;
    }
}

.ui-calendar-head {
    display: flex;
    align-items: center;
    gap: var(--kds-space-4);
    margin-block-end: var(--kds-space-8);
}

.ui-calendar-pick {
    min-block-size: 32px;
    padding: 2px 6px;
    border: 0;
    border-radius: var(--kds-radius-s);
    background: transparent;
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-weight-strong);
    cursor: pointer;
}

.ui-calendar-pick > option {
    background: var(--kds-color-surface);
    font-weight: var(--kds-weight-regular);
}

@media (pointer: coarse) {
    .ui-calendar-pick {
        min-block-size: 44px;
    }
}

.ui-calendar-turn {
    display: flex;
    margin-inline-start: auto;
}

.ui-calendar table {
    border-collapse: collapse;
}

.ui-calendar th {
    block-size: 2rem;
    padding: 0;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-regular);
}

.ui-calendar td {
    padding: 0;
}

.ui-calendar-day {
    display: grid;
    place-items: center;
    inline-size: var(--ui-day);
    block-size: var(--ui-day);
    border: var(--kds-size-border) solid transparent;
    border-radius: var(--kds-radius-full);
    font-size: var(--kds-type-label-size);
    font-variant-numeric: tabular-nums;
}

.ui-calendar-now {
    border-color: var(--kds-color-primary);
    color: var(--kds-color-primary);
    font-weight: var(--kds-weight-strong);
}

.ui-calendar-chosen {
    background: var(--kds-color-primary);
    color: var(--kds-color-on-primary);
    font-weight: var(--kds-weight-strong);
}

.ui-calendar-day:disabled {
    opacity: 0.4;
    cursor: not-allowed;
}
</style>
