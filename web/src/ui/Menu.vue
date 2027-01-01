<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useId } from 'vue';
import Icon from './Icon.vue';
import { iconCheck } from './icons/icons';
import type { MenuItem } from './menu';
import { type Placement, useAnchored, useOutsidePress } from './use/anchored';
import { useLinkHost } from './use/link';

// The trigger slot gets `props` to bind to a Button, IconButton or Chip:
//
//     <Menu :items="items" @choose="act">
//         <template #trigger="{ props }"><IconButton v-bind="props" :icon="iconMoreVert" label="…" /></template>
//     </Menu>
const props = defineProps<{
    items: readonly MenuItem[];
    label?: string | undefined;
    placement?: Placement | undefined;
}>();
const emit = defineEmits<{ choose: [id: string] }>();

const id = useId();
const open = ref(false);
const at = ref(0);
const host = useLinkHost();
const { panel, target, style, anchor, hangFrom, place } = useAnchored(open, {
    get placement() {
        return props.placement ?? 'below-end';
    },
});
/** Without a label the menu has the name of the button that opened it. */
const name = computed(() => anchor.value?.getAttribute('aria-label') ?? anchor.value?.textContent?.trim());
const checks = computed(() => props.items.some((i) => i.checked !== undefined));

const lines = () => [...(panel.value?.querySelectorAll<HTMLElement>('[role^="menuitem"]') ?? [])];

async function show(from: HTMLElement, last = false) {
    hangFrom(from);
    open.value = true;
    await nextTick();
    place();
    focusAt(last ? props.items.length - 1 : 0, last ? -1 : 1);
}

function focusAt(start: number, step: 1 | -1) {
    const n = props.items.length;
    let i = (start + n) % n;
    for (let tries = 0; tries < n && props.items[i]?.disabled; tries++) i = (i + step + n) % n;
    at.value = i;
    lines()[i]?.focus();
}

function close(focus = true) {
    if (!open.value) return;
    open.value = false;
    if (focus) anchor.value?.focus();
}

function choose(item: MenuItem) {
    if (item.disabled) return;
    if (item.checked === undefined) close();
    if (item.to !== undefined) host.go(item.to);
    else emit('choose', item.id);
}

let typed = '';
let typedAt = 0;

function find(letter: string) {
    const now = Date.now();
    typed = now - typedAt > 700 ? letter : typed + letter;
    typedAt = now;
    const n = props.items.length;
    // The same letter again goes to the next match.
    const start = typed.length > 1 ? at.value : at.value + 1;
    for (let i = 0; i < n; i++) {
        const j = (start + i) % n;
        const item = props.items[j]!;
        if (!item.disabled && item.label.toLocaleLowerCase().startsWith(typed.toLocaleLowerCase())) {
            focusAt(j, 1);
            return;
        }
    }
}

function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') focusAt(at.value + 1, 1);
    else if (e.key === 'ArrowUp') focusAt(at.value - 1, -1);
    else if (e.key === 'Home') focusAt(0, 1);
    else if (e.key === 'End') focusAt(props.items.length - 1, -1);
    else if (e.key === 'Escape') {
        close();
        e.stopPropagation();
    } else if (e.key === 'Tab') {
        // Focus goes back first, so that Tab moves on from the button.
        close();
        return;
    } else if (e.key.length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey && !e.altKey) find(e.key);
    else return;
    e.preventDefault();
}

const trigger = computed(() => ({
    'aria-haspopup': 'menu' as const,
    'aria-expanded': open.value,
    'aria-controls': open.value ? id : undefined,
    onClick: (e: MouseEvent) => {
        if (open.value) close();
        else void show(e.currentTarget as HTMLElement);
    },
    onKeydown: (e: KeyboardEvent) => {
        if (open.value || (e.key !== 'ArrowDown' && e.key !== 'ArrowUp')) return;
        e.preventDefault();
        void show(e.currentTarget as HTMLElement, e.key === 'ArrowUp');
    },
}));

useOutsidePress(
    open,
    () => [panel.value, anchor.value],
    () => close(false),
);

// For one menu that many lines share: it hangs from the button of the line it is about.
defineExpose({ show, close });
</script>

<template>
    <slot name="trigger" :props="trigger" :open="open" />
    <Teleport v-if="open" :to="target">
        <div
            :id="id"
            ref="panel"
            class="ui-menu"
            role="menu"
            tabindex="-1"
            :aria-label="label ?? name"
            :style="style"
            @keydown="key"
        >
            <template v-for="(item, i) in items" :key="item.id">
                <div v-if="item.divider && i > 0" class="ui-menu-line" role="separator" />
                <button
                    type="button"
                    :class="['ui-menu-item ui-press', { 'ui-menu-danger': item.danger }]"
                    :role="item.checked === undefined ? 'menuitem' : 'menuitemcheckbox'"
                    :aria-checked="item.checked"
                    :aria-disabled="item.disabled || undefined"
                    :tabindex="i === at ? 0 : -1"
                    @click="choose(item)"
                    @focus="at = i"
                >
                    <span v-if="checks" class="ui-menu-tick"
                        ><Icon v-if="item.checked" :icon="iconCheck" size="s"
                    /></span>
                    <Icon v-if="item.icon" :icon="item.icon" size="s" />
                    <span class="ui-menu-label">{{ item.label }}</span>
                    <span v-if="item.note" class="ui-menu-note">{{ item.note }}</span>
                </button>
            </template>
        </div>
    </Teleport>
</template>

<style>
.ui-menu {
    z-index: 50;
    min-inline-size: 12rem;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: 6px;
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-m);
    background: var(--kds-elevation-e2-surface);
    color: var(--kds-color-on-surface);
    box-shadow: var(--ui-shadow-over);
    animation: ui-appear var(--kds-motion-effects-fast) linear;
}

.ui-menu-item {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    inline-size: 100%;
    min-block-size: calc(var(--ui-control) - 4px);
    padding: var(--kds-space-4) 10px;
    border-radius: var(--kds-radius-s);
    font-size: var(--ui-ink-size);
    line-height: 1.45;
}

@media (pointer: coarse) {
    .ui-menu-item {
        min-block-size: var(--ui-control);
    }
}

.ui-menu-item > .ui-icon {
    color: var(--kds-color-on-surface-variant);
}

.ui-menu-item:focus-visible {
    outline-offset: -2px;
}

.ui-menu-item[aria-disabled='true'] {
    opacity: 0.45;
    cursor: not-allowed;
}

.ui-menu-danger,
.ui-menu-danger > .ui-icon {
    color: var(--kds-color-error);
}

.ui-menu-tick {
    display: grid;
    flex: none;
    inline-size: 1.125rem;
    color: var(--kds-color-primary);
}

.ui-menu-label {
    flex: 1;
    min-inline-size: 0;
}

.ui-menu-note {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.ui-menu-line {
    margin: 6px 10px;
    border-block-start: 1px solid var(--kds-color-divider);
}
</style>
