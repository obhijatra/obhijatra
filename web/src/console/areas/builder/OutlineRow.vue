<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { common } from '@/lib/i18n';
import Icon from '@/ui/Icon.vue';
import {
    iconAdd,
    iconBlock,
    iconCheckBox,
    iconDragIndicator,
    iconError,
    iconExpandMore,
    iconMoreVert,
    iconRoute,
    iconWarning,
} from '@/ui/icons/icons';
import type { IconShape } from '@/ui/icons/shape';
import { b } from './words';

// One line of the outline. There can be a thousand, so it knows only what it shows, and the tree does all the work:
// `data-do` says what a press on a part of it is for.
defineProps<{
    id: number;
    title: string;
    /** False: the question has no wording, and `title` is its name. */
    worded: boolean;
    language: string | undefined;
    icon: IconShape;
    type: string;
    depth: number;
    at: number;
    of: number;
    /** Undefined for what can hold nothing. */
    open: boolean | undefined;
    /** The keyboard comes here with Tab. */
    here: boolean;
    /** It is the one that can be changed beside the outline. */
    current: boolean;
    chosen: boolean;
    choosing: boolean;
    /** Something is being done with it: it was cut, or is being dragged. */
    away: boolean;
    /** Something would be dropped into it. */
    target: boolean;
    quiet: boolean;
    required: boolean;
    condition: boolean;
    disabled: boolean;
    mistakes: number;
    hints: number;
    tools: 'none' | 'mouse' | 'touch';
}>();
</script>

<template>
    <div
        :id="`outline-${id}`"
        role="treeitem"
        :class="[
            'outline-row',
            {
                'outline-current': current,
                'outline-chosen': chosen,
                'outline-away': away,
                'outline-target': target,
                'outline-quiet': quiet,
            },
        ]"
        :style="{ '--depth': Math.min(depth, 8) }"
        :data-item="id"
        :tabindex="here ? 0 : -1"
        :aria-level="depth + 1"
        :aria-posinset="at"
        :aria-setsize="of"
        :aria-expanded="open"
        :aria-selected="chosen"
        :aria-current="current || undefined"
        :aria-labelledby="`outline-${id}-title outline-${id}-signs`"
    >
        <span v-if="open !== undefined" class="outline-fold" data-do="fold">
            <Icon :icon="iconExpandMore" size="s" :class="{ 'outline-shut': !open }" />
        </span>
        <span class="outline-icon">
            <Icon v-if="chosen" :icon="iconCheckBox" size="s" filled />
            <span v-else-if="choosing" class="outline-box" />
            <Icon v-else :icon="icon" size="s" />
        </span>
        <span
            :id="`outline-${id}-title`"
            :class="['outline-title', { 'outline-bare': !worded }]"
            dir="auto"
            :lang="worded ? language : undefined"
            >{{ title }}</span
        >
        <span :id="`outline-${id}-signs`" class="outline-signs">
            <span class="ui-visually-hidden">{{ type }}</span>
            <span v-if="required" class="outline-required" role="img" :aria-label="common('required')"
                >*</span
            >
            <Icon v-if="condition" :icon="iconRoute" size="s" :label="b('sign_condition')" />
            <Icon v-if="disabled" :icon="iconBlock" size="s" :label="b('sign_disabled')" />
            <Icon
                v-if="mistakes"
                :icon="iconError"
                size="s"
                filled
                class="outline-mistake"
                :label="b('sign_mistakes', { n: mistakes })"
            />
            <Icon
                v-else-if="hints"
                :icon="iconWarning"
                size="s"
                class="outline-hint"
                :label="b('sign_hints', { n: hints })"
            />
        </span>
        <span v-if="tools !== 'none'" class="outline-tools">
            <button
                v-if="tools === 'mouse'"
                type="button"
                tabindex="-1"
                class="ui-press"
                data-do="add"
                :title="b('add_below')"
                :aria-label="b('add_here', { name: title })"
            >
                <Icon :icon="iconAdd" size="s" />
            </button>
            <button
                type="button"
                tabindex="-1"
                class="ui-press"
                data-do="menu"
                aria-haspopup="menu"
                :aria-label="b('row_menu', { name: title })"
            >
                <Icon :icon="iconMoreVert" size="s" />
            </button>
            <span v-if="tools === 'touch'" class="outline-handle" data-do="drag">
                <Icon :icon="iconDragIndicator" size="s" />
            </span>
        </span>
    </div>
</template>

<style>
.outline-row {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
    min-block-size: var(--ui-control);
    padding-block: var(--kds-space-4);
    padding-inline: calc(var(--kds-space-8) + var(--outline-arrow) + var(--depth) * var(--outline-indent))
        var(--kds-space-8);
    border-radius: var(--kds-radius-s);
    font-size: var(--ui-ink-size);
    line-height: 1.4;
    cursor: pointer;
    user-select: none;
    -webkit-user-select: none;
    -webkit-touch-callout: none;
    /* Those out of sight cost nothing, and are still found by the browser's search and by screen readers. */
    content-visibility: auto;
    contain-intrinsic-block-size: auto 40px;
}

.outline-row:focus-visible {
    outline-offset: -2px;
}

@media (hover: hover) {
    .outline-row:hover {
        background: var(--kds-color-surface-container-high);
    }
}

.outline-row.outline-chosen {
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
}

.outline-row.outline-current {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
}

.outline-current::before {
    content: '';
    position: absolute;
    inset-block: 6px;
    inset-inline-start: 0;
    inline-size: 3px;
    border-radius: 3px;
    background: var(--kds-color-primary);
}

[data-kds-scheme$='-hc'] :is(.outline-current, .outline-chosen) {
    outline: 2px solid var(--kds-color-outline);
    outline-offset: -2px;
}

[data-kds-scheme$='-hc'] .outline-row:focus-visible {
    outline-color: var(--kds-color-focus-ring);
}

.outline-away {
    opacity: 0.45;
}

.outline-target {
    outline: 2px solid var(--kds-color-primary);
    outline-offset: -2px;
}

.outline-fold,
.outline-icon {
    display: grid;
    flex: none;
    place-items: center;
}

.outline-fold {
    position: absolute;
    inset-block: 0;
    inset-inline-start: calc(var(--depth) * var(--outline-indent));
    inline-size: calc(1.125rem + var(--kds-space-12));
    color: var(--kds-color-on-surface-variant);
}

.outline-fold > .ui-icon {
    transition: transform var(--kds-motion-spatial-fast) var(--kds-ease-standard);
}

.outline-fold > .outline-shut {
    transform: rotate(-90deg);
}

[dir='rtl'] .outline-fold > .outline-shut {
    transform: rotate(90deg);
}

.outline-icon {
    color: var(--kds-color-on-surface-variant);
}

.outline-chosen > .outline-icon {
    color: var(--kds-color-primary);
}

.outline-box {
    inline-size: 0.875rem;
    block-size: 0.875rem;
    margin: 0.125rem;
    border: 2px solid var(--kds-color-outline);
    border-radius: 2px;
}

.outline-title {
    display: -webkit-box;
    overflow: hidden;
    flex: 1;
    min-inline-size: 0;
    overflow-wrap: anywhere;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
}

.outline-row[aria-expanded] > .outline-title {
    font-weight: var(--kds-weight-strong);
}

.outline-quiet > .outline-title,
.outline-bare {
    color: var(--kds-color-on-surface-variant);
}

.outline-signs {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
}

.outline-required {
    color: var(--kds-color-error);
    font-weight: var(--kds-weight-strong);
}

.outline-mistake {
    color: var(--kds-color-error);
}

.outline-hint {
    color: var(--kds-color-warning);
}

.outline-tools {
    display: flex;
    flex: none;
    align-items: center;
    margin-block: calc(-1 * var(--kds-space-4));
    margin-inline-end: calc(-1 * var(--kds-space-8));
}

.outline-tools > * {
    display: grid;
    place-items: center;
    inline-size: 28px;
    block-size: 32px;
    border-radius: var(--kds-radius-s);
    color: var(--kds-color-on-surface-variant);
}

@media (pointer: coarse) {
    .outline-row {
        contain-intrinsic-block-size: auto 48px;
    }

    .outline-tools > * {
        inline-size: 44px;
        block-size: 48px;
    }

    .outline-tools > .outline-handle {
        margin-inline-start: -8px;
        /* A finger on it moves the line and not the page. */
        touch-action: none;
    }
}

@media (forced-colors: active) {
    :is(.outline-current, .outline-chosen, .outline-target) {
        outline: 2px solid Highlight;
        outline-offset: -2px;
    }
}
</style>
