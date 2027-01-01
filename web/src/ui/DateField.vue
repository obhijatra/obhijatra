<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatDate } from '@/lib/i18n/format';
import { locale } from '@/lib/i18n/locale';
import Button from './Button.vue';
import Calendar from './Calendar.vue';
import Field from './Field.vue';
import type { FieldProps } from './field';
import IconButton from './IconButton.vue';
import { iconCalendarToday } from './icons/icons';
import { useAnchored, useOutsidePress } from './use/anchored';
import { fromIso, readDate, toDate, today, toIso } from './use/dates';

defineOptions({ inheritAttrs: false });

// The browser's own date box writes dates in the order and digits of the browser's language, not of
// the website's. This one takes a typed date in any common way of writing and answers with the date
// in words, so that a mistaken day or month shows at once.
const props = defineProps<
    FieldProps & {
        /** The first and last day allowed, as 2026-12-26. */
        min?: string | undefined;
        max?: string | undefined;
        disabled?: boolean | undefined;
    }
>();
/** A day as 2026-12-26, or null. */
const model = defineModel<string | null>({ default: null });

const text = ref('');
const problem = ref<'date_unclear' | 'date_early' | 'date_late' | null>(null);
const open = ref(false);
const box = useTemplateRef<HTMLElement>('box');
const input = useTemplateRef<HTMLInputElement>('input');
const calendar = useTemplateRef<{ focus(): void }>('calendar');
const { panel, target, style, hangFrom } = useAnchored(open);

const words = (iso: string) => formatDate(toDate(fromIso(iso)!));
const shownError = computed(() => {
    if (props.error) return props.error;
    if (problem.value === 'date_early') return common('date_early', { date: words(props.min!) });
    if (problem.value === 'date_late') return common('date_late', { date: words(props.max!) });
    return problem.value ? common(problem.value) : undefined;
});

// For whoever sends the form: what cannot be read is no day, but it is not nothing either.
watch(problem, (now) => input.value?.setCustomValidity(now ?? ''), { flush: 'sync' });

// Another field can be the limit of this one, and what was too late may not be so any more.
watch(
    () => [props.min, props.max],
    () => (problem.value === 'date_early' || problem.value === 'date_late') && read(),
);

watch(
    [model, locale],
    () => {
        if (fromIso(model.value)) {
            text.value = words(model.value!);
            problem.value = null;
        } else if (!problem.value) {
            text.value = '';
        }
    },
    { immediate: true },
);

function read() {
    if (!text.value.trim()) {
        problem.value = null;
        model.value = null;
        return;
    }
    const day = readDate(text.value);
    const iso = day && toIso(day);
    problem.value =
        iso === null
            ? 'date_unclear'
            : props.min && iso < props.min
              ? 'date_early'
              : props.max && iso > props.max
                ? 'date_late'
                : null;
    if (problem.value) model.value = null;
    else {
        model.value = iso;
        text.value = words(iso!);
    }
}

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

function choose(iso: string | null) {
    problem.value = null;
    model.value = iso;
    if (iso === null) text.value = '';
    close();
}

function left(e: FocusEvent) {
    const to = e.relatedTarget as Node | null;
    // Nothing gets the focus when a disabled day is pressed; that is not leaving.
    if (to && !panel.value?.contains(to) && !box.value?.contains(to)) close(false);
}

function key(e: KeyboardEvent) {
    if (e.key !== 'Escape') return;
    e.stopPropagation();
    e.preventDefault();
    close();
}

const todayIso = computed(() => toIso(today()));
const todayAllowed = computed(
    () => (!props.min || todayIso.value >= props.min) && (!props.max || todayIso.value <= props.max),
);
useOutsidePress(
    open,
    () => [panel.value, box.value],
    () => close(false),
);
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <Field
        v-slot="{ attrs }"
        v-bind="{ label, hint, required, optional, hideLabel }"
        :error="shownError"
        :control-id="$attrs.id as string | undefined"
    >
        <span ref="box" :class="['ui-box ui-box-date', { 'ui-box-off': disabled }]">
            <input
                ref="input"
                v-model="text"
                type="text"
                autocomplete="off"
                :placeholder="common('date_example')"
                :disabled="disabled"
                v-bind="{ ...$attrs, ...attrs }"
                @change="read"
                @keydown.enter="read"
            />
            <IconButton
                :icon="iconCalendarToday"
                :label="common('date_choose')"
                :disabled="disabled"
                aria-haspopup="dialog"
                :aria-expanded="open"
                @click="toggle"
            />
        </span>
        <Teleport v-if="open" :to="target">
            <!-- Takes the focus itself when something in it that is no button is pressed. -->
            <div
                ref="panel"
                class="ui-date-panel"
                role="dialog"
                tabindex="-1"
                :aria-label="common('date_choose')"
                :style="style"
                @keydown="key"
                @focusout="left"
            >
                <Calendar ref="calendar" :chosen="model" :min="min" :max="max" @choose="choose" />
                <div class="ui-date-actions">
                    <Button kind="text" :disabled="!todayAllowed" @click="choose(todayIso)">{{
                        common('today')
                    }}</Button>
                    <Button v-if="model && !required" kind="text" @click="choose(null)">{{
                        common('clear')
                    }}</Button>
                </div>
            </div>
        </Teleport>
    </Field>
</template>

<style>
.ui-box-date {
    max-inline-size: 20rem;
}

.ui-date-panel {
    z-index: 50;
    overflow-y: auto;
    padding: var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-l);
    background: var(--kds-elevation-e2-surface);
    box-shadow: var(--ui-shadow-over);
    animation: ui-appear var(--kds-motion-effects-fast) linear;
}

.ui-date-actions {
    display: flex;
    justify-content: space-between;
    margin-block-start: var(--kds-space-4);
}
</style>
