<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="T extends string | number">
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, useId, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import Field from './Field.vue';
import type { FieldProps } from './field';
import Icon from './Icon.vue';
import IconButton from './IconButton.vue';
import { iconCheck, iconClose, iconExpandMore } from './icons/icons';
import type { Option } from './options';
import Spinner from './Spinner.vue';
import { useAnchored } from './use/anchored';

defineOptions({ inheritAttrs: false });

const props = defineProps<
    FieldProps & {
        /** All choices, or a function that asks for those that match what was typed. */
        options:
            readonly Option<T>[] | ((query: string, signal: AbortSignal) => Promise<readonly Option<T>[]>);
        /** The name of the chosen value, for when `options` is a function and has not been asked yet. */
        chosenLabel?: string | undefined;
        placeholder?: string | undefined;
        disabled?: boolean | undefined;
        /** Allows going back to "nothing chosen". */
        clearable?: boolean | undefined;
        width?: 'xs' | 's' | 'm' | undefined;
    }
>();
const model = defineModel<T | null>({ default: null });

const listId = useId();
const open = ref(false);
/** What the person is typing; null while the box shows the chosen value. */
const query = ref<string | null>(null);
const active = ref(-1);
const found = shallowRef<readonly Option<T>[]>([]);
const state = ref<'ready' | 'loading' | 'failed'>('ready');
const lastChosen = shallowRef<Option<T> | null>(null);
const input = useTemplateRef<HTMLInputElement>('input');
const list = useTemplateRef<HTMLElement>('list');
const { panel, target, style, place, hangFrom } = useAnchored(open, {
    matchWidth: true,
    maxHeight: 360,
    scroller: () => list.value,
});
const setPanel = (el: unknown) => (panel.value = el as HTMLElement | null);

const chosen = computed(() => {
    if (model.value === null) return null;
    if (lastChosen.value?.value === model.value) return lastChosen.value;
    if (typeof props.options !== 'function')
        return props.options.find((o) => o.value === model.value) ?? null;
    return found.value.find((o) => o.value === model.value) ?? null;
});
const text = computed(
    () => query.value ?? chosen.value?.label ?? (model.value === null ? '' : (props.chosenLabel ?? '')),
);

// The same letter can be stored in two ways (য় is one or two code points); both must match.
const plain = (s: string) => s.normalize('NFC').toLocaleLowerCase();
const indexed = computed(() =>
    typeof props.options === 'function'
        ? []
        : props.options.map((option) => ({ option, text: plain(`${option.label} ${option.hint ?? ''}`) })),
);

let running: AbortController | undefined;
let timer: ReturnType<typeof setTimeout> | undefined;

function look() {
    clearTimeout(timer);
    const q = (query.value ?? '').trim();
    if (typeof props.options !== 'function') {
        const words = plain(q).split(/\s+/).filter(Boolean);
        found.value = words.length
            ? indexed.value.filter((x) => words.every((w) => x.text.includes(w))).map((x) => x.option)
            : props.options;
        settle();
        return;
    }
    state.value = 'loading';
    timer = setTimeout(() => void ask(q), q ? 200 : 0);
}

async function ask(q: string) {
    if (typeof props.options !== 'function') return;
    running?.abort();
    const mine = (running = new AbortController());
    try {
        const result = await props.options(q, mine.signal);
        if (running !== mine) return;
        found.value = result;
        state.value = 'ready';
        settle();
    } catch {
        if (running === mine) state.value = 'failed';
    }
}

/** After new results: point at the chosen value, or at the first match while typing. */
function settle() {
    const at = query.value ? 0 : found.value.findIndex((o) => o.value === model.value);
    active.value = found.value.length ? Math.max(at, query.value ? 0 : -1) : -1;
    void nextTick(() => {
        place();
        if (active.value >= 0) show(active.value, 'centre');
        else scrollTo(0);
    });
}

// Only the rows in view are drawn. All rows are equally high, so their place follows from their number.
const rowHeight = ref(44);
const scrolled = ref(0);
const viewHeight = ref(320);
const EXTRA = 6;
const first = computed(() => Math.max(0, Math.floor(scrolled.value / rowHeight.value) - EXTRA));
const last = computed(() =>
    Math.min(found.value.length, Math.ceil((scrolled.value + viewHeight.value) / rowHeight.value) + EXTRA),
);
const rows = computed(() =>
    found.value.slice(first.value, last.value).map((option, i) => ({ option, at: first.value + i })),
);

function measure() {
    const row = list.value?.querySelector<HTMLElement>('[role="option"]');
    if (row?.offsetHeight) rowHeight.value = row.offsetHeight;
    if (list.value?.clientHeight) viewHeight.value = list.value.clientHeight;
}

function scrollTo(top: number) {
    if (list.value) list.value.scrollTop = top;
    scrolled.value = list.value?.scrollTop ?? 0;
}

function show(at: number, where: 'nearest' | 'centre' = 'nearest') {
    measure();
    const top = at * rowHeight.value;
    const height = viewHeight.value;
    if (where === 'centre') scrollTo(top - (height - rowHeight.value) / 2);
    else if (top < scrolled.value) scrollTo(top);
    else if (top + rowHeight.value > scrolled.value + height) scrollTo(top + rowHeight.value - height);
}

function start() {
    if (open.value || props.disabled) return;
    hangFrom(input.value!.closest<HTMLElement>('.ui-box')!);
    open.value = true;
    look();
}

function stop() {
    open.value = false;
    query.value = null;
    clearTimeout(timer);
    running?.abort();
    running = undefined;
}

function typed(e: Event) {
    query.value = (e.target as HTMLInputElement).value;
    if (open.value) look();
    else start();
}

function choose(option: Option<T> | undefined) {
    if (!option || option.disabled) return;
    lastChosen.value = option;
    model.value = option.value;
    stop();
}

function clear() {
    model.value = null;
    stop();
    input.value?.focus();
}

function leave() {
    // Emptying the box means "nothing", where nothing is allowed.
    if (props.clearable && query.value !== null && !query.value.trim()) model.value = null;
    stop();
}

function move(step: number) {
    if (!open.value) {
        start();
        return;
    }
    const n = found.value.length;
    if (!n) return;
    let at = active.value;
    if (at < 0) at = step > 0 ? -1 : 0;
    // Past the end is the beginning. Choices that cannot be taken are passed over.
    for (let i = 0; i < n; i++) {
        at = (at + step + n) % n;
        if (!found.value[at]?.disabled) break;
    }
    active.value = at;
    show(at);
}

function jump(step: number) {
    const n = found.value.length;
    if (!open.value || !n) return;
    active.value = Math.max(0, Math.min(n - 1, Math.max(active.value, 0) + step));
    show(active.value);
}

function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    const page = Math.max(1, Math.floor(viewHeight.value / rowHeight.value) - 1);
    if (e.key === 'ArrowDown') move(1);
    else if (e.key === 'ArrowUp') move(-1);
    else if (e.key === 'PageDown' && open.value) jump(page);
    else if (e.key === 'PageUp' && open.value) jump(-page);
    else if (e.key === 'Enter' && open.value) choose(found.value[active.value]);
    else if (e.key === 'Escape' && open.value) {
        stop();
        // The dialog around it stays open.
        e.stopPropagation();
    } else return;
    e.preventDefault();
}

watch(
    () => props.options,
    () => {
        if (open.value) look();
    },
);
onBeforeUnmount(stop);
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <Field
        v-slot="{ attrs }"
        v-bind="{ label, hint, error, required, optional, hideLabel }"
        :control-id="$attrs.id as string | undefined"
    >
        <span :class="['ui-box', width && `ui-box-${width}`, { 'ui-box-off': disabled }]">
            <input
                ref="input"
                type="text"
                role="combobox"
                autocomplete="off"
                autocapitalize="off"
                spellcheck="false"
                aria-autocomplete="list"
                :aria-expanded="open"
                :aria-controls="open ? listId : undefined"
                :aria-activedescendant="open && active >= 0 ? `${listId}-${active}` : undefined"
                :value="text"
                :placeholder="placeholder"
                :disabled="disabled"
                v-bind="{ ...$attrs, ...attrs }"
                @input="typed"
                @click="start"
                @keydown="key"
                @focus="input?.select()"
                @blur="leave"
            />
            <IconButton
                v-if="clearable && model !== null && !disabled"
                :icon="iconClose"
                :label="common('clear')"
                small
                @click="clear"
            />
            <Icon :icon="iconExpandMore" class="ui-combo-arrow" />
        </span>
        <Teleport v-if="open" :to="target">
            <!-- A press on the list must not take the focus from the box. -->
            <div :ref="setPanel" class="ui-combo-panel" :style="style" @mousedown.prevent>
                <p v-if="state === 'loading'" class="ui-combo-note"><Spinner />{{ common('loading') }}</p>
                <p v-else-if="state === 'failed'" class="ui-combo-note">
                    {{ common('choices_failed') }}
                    <button type="button" class="ui-combo-retry" tabindex="-1" @click="look">
                        {{ common('try_again') }}
                    </button>
                </p>
                <p v-else-if="!found.length" class="ui-combo-note">{{ common('no_match') }}</p>
                <ul
                    v-show="state === 'ready' && found.length"
                    :id="listId"
                    ref="list"
                    class="ui-combo-list"
                    role="listbox"
                    :aria-label="label"
                    @scroll.passive="scrolled = list?.scrollTop ?? 0"
                    :style="{
                        '--ui-rows-above': `${first * rowHeight}px`,
                        '--ui-rows-below': `${(found.length - last) * rowHeight}px`,
                    }"
                >
                    <li
                        v-for="{ option, at } in rows"
                        :id="`${listId}-${at}`"
                        :key="String(option.value)"
                        :class="[
                            'ui-combo-option',
                            { 'ui-combo-active': at === active, 'ui-combo-two': option.hint },
                        ]"
                        role="option"
                        :aria-selected="option.value === model"
                        :aria-disabled="option.disabled || undefined"
                        :aria-setsize="found.length"
                        :aria-posinset="at + 1"
                        @click="choose(option)"
                        @pointermove="active = at"
                    >
                        <span class="ui-combo-text">
                            <span class="ui-combo-line">{{ option.label }}</span>
                            <span v-if="option.hint" class="ui-combo-line ui-combo-hint">{{
                                option.hint
                            }}</span>
                        </span>
                        <Icon v-if="option.value === model" :icon="iconCheck" size="s" />
                    </li>
                </ul>
            </div>
        </Teleport>
        <span class="ui-visually-hidden" role="status">{{
            open && state === 'ready' ? common('results', { n: found.length }) : ''
        }}</span>
    </Field>
</template>

<style>
.ui-combo-arrow {
    margin-inline: 4px 12px;
    color: var(--kds-color-on-surface-variant);
    pointer-events: none;
}

.ui-combo-panel {
    z-index: 50;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    /* Until its place is known. Without it every one of thousands of rows would be drawn first. */
    max-block-size: 360px;
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-m);
    background: var(--kds-elevation-e2-surface);
    color: var(--kds-color-on-surface);
    box-shadow: var(--ui-shadow-over);
    animation: ui-appear var(--kds-motion-effects-fast) linear;
}

.ui-combo-list {
    min-block-size: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
}

/* The room of the rows that are not drawn. */
.ui-combo-list::before,
.ui-combo-list::after {
    display: block;
    block-size: var(--ui-rows-above);
    content: '';
}

.ui-combo-list::after {
    block-size: var(--ui-rows-below);
}

.ui-combo-option {
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
    block-size: var(--ui-row);
    padding-inline: 14px;
    cursor: pointer;
}

.ui-combo-two {
    block-size: calc(var(--ui-row) + 16px);
}

.ui-combo-active {
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
}

[data-kds-scheme$='-hc'] .ui-combo-active {
    outline: 2px solid currentColor;
    outline-offset: -3px;
}

.ui-combo-option[aria-selected='true'] {
    font-weight: var(--kds-weight-strong);
}

.ui-combo-option[aria-disabled='true'] {
    opacity: 0.45;
    cursor: not-allowed;
}

.ui-combo-text {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-inline-size: 0;
}

.ui-combo-line {
    overflow: hidden;
    line-height: 1.45;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.ui-combo-hint {
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-regular);
}

.ui-combo-note {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    min-block-size: var(--ui-row);
    padding: var(--kds-space-8) 14px;
    color: var(--kds-color-on-surface-variant);
}

.ui-combo-retry {
    color: var(--kds-color-link);
    font-weight: var(--kds-weight-strong);
    text-decoration: underline;
}

@media (forced-colors: active) {
    .ui-combo-active {
        outline: 2px solid Highlight;
        outline-offset: -2px;
    }
}
</style>
