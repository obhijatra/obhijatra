<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatDate } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import Calendar from '@/ui/Calendar.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconCalendarToday } from '@/ui/icons/icons';
import { useAnchored, useOutsidePress } from '@/ui/use/anchored';
import { fromIso, toDate, today, toIso } from '@/ui/use/dates';
import { readDay } from '../typed';
import '@/ui/styles/box.css';

// A day in the ordinary calendar: typed in any common way, or chosen from a month.
const props = defineProps<{ text: string }>();
const emit = defineEmits<{ typing: [text: string]; put: [text: string]; leave: [] }>();
defineOptions({ inheritAttrs: false });

const open = ref(false);
const box = useTemplateRef<HTMLElement>('box');
const input = useTemplateRef<HTMLInputElement>('input');
const calendar = useTemplateRef<{ focus(): void }>('calendar');
const { panel, target, style, hangFrom } = useAnchored(open);

const day = computed(() => readDay(props.text));
/** With the day of the week, so that a wrong day or month is noticed. */
const words = computed(() => day.value && formatDate(toDate(day.value), 'full'));

async function toggle() {
    if (open.value) return close();
    hangFrom(box.value!);
    open.value = true;
    await nextTick();
    calendar.value?.focus();
}

function close(focus = true) {
    open.value = false;
    if (focus) input.value?.focus();
}

function choose(iso: string) {
    emit('put', formatDate(toDate(fromIso(iso)!)));
    close();
}

function left(e: FocusEvent) {
    const to = e.relatedTarget as Node | null;
    if (to && !panel.value?.contains(to) && !box.value?.contains(to)) close(false);
}

function escape(e: KeyboardEvent) {
    e.stopPropagation();
    e.preventDefault();
    close();
}

useOutsidePress(
    open,
    () => [panel.value, box.value],
    () => close(false),
);
</script>

<template>
    <div>
        <span ref="box" class="ui-box fill-date">
            <input
                ref="input"
                class="fill-input"
                type="text"
                autocomplete="off"
                enterkeyhint="next"
                :placeholder="common('date_example')"
                :value="text"
                v-bind="$attrs"
                @input="emit('typing', ($event.target as HTMLInputElement).value)"
                @blur="emit('leave')"
            />
            <IconButton
                :icon="iconCalendarToday"
                :label="common('date_choose')"
                aria-haspopup="dialog"
                :aria-expanded="open"
                @click="toggle"
            />
        </span>
        <p v-if="words" class="ui-field-note">{{ words }}</p>
        <Teleport v-if="open" :to="target">
            <div
                ref="panel"
                class="fill-date-panel"
                role="dialog"
                tabindex="-1"
                :aria-label="common('date_choose')"
                :style="style"
                @keydown.esc="escape"
                @focusout="left"
            >
                <Calendar ref="calendar" :chosen="day && toIso(day)" @choose="choose" />
                <Button kind="text" @click="choose(toIso(today()))">{{ common('today') }}</Button>
            </div>
        </Teleport>
    </div>
</template>

<style>
.fill-date {
    max-inline-size: 20rem;
}

.fill-date-panel {
    z-index: 50;
    overflow-y: auto;
    padding: var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-l);
    background: var(--kds-elevation-e2-surface);
    box-shadow: var(--ui-shadow-over);
}
</style>
