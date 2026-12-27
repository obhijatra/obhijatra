<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useTemplateRef } from 'vue';
import Anchor from './Anchor.vue';
import Badge from './Badge.vue';
import Icon from './Icon.vue';
import type { NavItem } from './nav';
import { useBottomBar } from './use/bottomBar';

// Three to five places at the foot of a phone screen. The "end" slot takes a button that looks like
// them (class "ui-bottomnav-item"), for "More".
defineProps<{ label: string; items: readonly NavItem[] }>();
const bar = useTemplateRef<HTMLElement>('bar');
useBottomBar(bar);
</script>

<template>
    <nav ref="bar" class="ui-bottomnav" :aria-label="label">
        <Anchor
            v-for="item in items"
            :key="item.to"
            :to="item.to"
            class="ui-bottomnav-item"
            :aria-current="item.current ? 'page' : undefined"
        >
            <span class="ui-bottomnav-icon">
                <Icon :icon="item.icon" :filled="item.current" />
                <Badge
                    v-if="item.count"
                    :count="item.count"
                    v-bind="item.countLabel ? { label: item.countLabel } : {}"
                />
            </span>
            <span class="ui-bottomnav-label">{{ item.short ?? item.label }}</span>
        </Anchor>
        <slot name="end" />
    </nav>
</template>

<style>
.ui-bottomnav {
    position: fixed;
    inset-inline: 0;
    inset-block-end: 0;
    z-index: 20;
    display: flex;
    justify-content: center;
    padding-block-end: env(safe-area-inset-bottom);
    border-block-start: 1px solid var(--kds-color-divider);
    background: var(--kds-elevation-e2-surface);
}

.ui-bottomnav-item {
    display: flex;
    flex: 1 1 0;
    flex-direction: column;
    align-items: center;
    gap: 2px;
    min-inline-size: 0;
    max-inline-size: 10rem;
    min-block-size: 64px;
    padding: 6px 0 8px;
    color: var(--kds-color-on-surface-variant);
    text-decoration: none;
    -webkit-user-select: none;
    user-select: none;
}

.ui-bottomnav-icon {
    position: relative;
    display: grid;
    place-items: center;
    inline-size: 60px;
    block-size: 30px;
    border: 1px solid transparent;
    border-radius: var(--kds-radius-full);
}

.ui-bottomnav-icon > .ui-badge {
    position: absolute;
    box-shadow: 0 0 0 2px var(--kds-elevation-e2-surface);
    inset-block-start: -6px;
    inset-inline-start: 38px;
}

/* The bar keeps its height when letters are made larger: five places must still fit side by side. A
   number sits at the corner of its icon and must leave that to be seen, so it is small, too. */
.ui-bottomnav .ui-icon {
    inline-size: 24px;
    block-size: 24px;
}

.ui-bottomnav .ui-badge {
    min-inline-size: 20px;
    block-size: 20px;
    padding-inline: 2px;
    font-size: min(calc(var(--kds-type-caption-size) - 2px), 14px);
}

.ui-bottomnav-label {
    max-inline-size: 100%;
    overflow: hidden;
    font-size: min(var(--kds-type-caption-size), 15px);
    line-height: 1.35;
    text-align: center;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.ui-bottomnav-item[aria-current='page'] {
    color: var(--kds-color-on-surface);
    font-weight: var(--kds-weight-strong);
}

.ui-bottomnav-item[aria-current='page'] > .ui-bottomnav-icon {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
}

.ui-bottomnav-item:focus-visible {
    outline-offset: -4px;
    border-radius: var(--kds-radius-m);
}

@media (forced-colors: active) {
    .ui-bottomnav-item[aria-current='page'] > .ui-bottomnav-icon {
        border: 2px solid Highlight;
    }
}

@media print {
    .ui-bottomnav {
        display: none;
    }
}
</style>
