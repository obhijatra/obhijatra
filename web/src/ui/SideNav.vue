<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Anchor from './Anchor.vue';
import Badge from './Badge.vue';
import Icon from './Icon.vue';
import type { NavItem } from './nav';

// The list of places in the console. `rail` lets it shrink to icons with small names on middle-sized
// screens. Slots: "head" (the product and the organisation) and "foot" (the signed-in person).
defineProps<{ label: string; items: readonly NavItem[]; rail?: boolean | undefined }>();
defineEmits<{ go: [] }>();
</script>

<template>
    <div :class="['ui-sidenav', { 'ui-sidenav-may-rail': rail }]">
        <div v-if="$slots.head" class="ui-sidenav-head"><slot name="head" /></div>
        <nav :aria-label="label">
            <ul class="ui-sidenav-list">
                <li v-for="item in items" :key="item.to">
                    <p v-if="item.group" class="ui-sidenav-group">{{ item.group }}</p>
                    <Anchor
                        :to="item.to"
                        class="ui-sidenav-item ui-press"
                        :aria-current="item.current ? 'page' : undefined"
                        @click="$emit('go')"
                    >
                        <Icon :icon="item.icon" :filled="item.current" />
                        <span class="ui-sidenav-label">{{ item.label }}</span>
                        <Badge
                            v-if="item.count"
                            :count="item.count"
                            v-bind="item.countLabel ? { label: item.countLabel } : {}"
                        />
                    </Anchor>
                </li>
            </ul>
        </nav>
        <div v-if="$slots.foot" class="ui-sidenav-foot"><slot name="foot" /></div>
    </div>
</template>

<style>
.ui-sidenav {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    block-size: 100%;
    overflow-y: auto;
    padding: var(--kds-space-24) var(--kds-space-12) var(--kds-space-12);
}

.ui-sidenav-head {
    padding: 0 var(--kds-space-16) var(--kds-space-12);
}

.ui-sidenav > nav {
    flex: 1;
}

.ui-sidenav-list {
    display: flex;
    flex-direction: column;
    gap: 2px;
}

.ui-sidenav-group {
    padding: var(--kds-space-16) var(--kds-space-16) var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
}

.ui-sidenav-item {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    min-block-size: max(var(--ui-control), 44px);
    padding: var(--kds-space-4) var(--kds-space-16);
    border-radius: var(--kds-radius-full);
    color: var(--kds-color-on-surface-variant);
    line-height: 1.35;
    text-decoration: none;
}

.ui-sidenav-label {
    flex: 1;
    min-inline-size: 0;
}

.ui-sidenav-item[aria-current='page'] {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
    font-weight: var(--kds-weight-strong);
}

[data-kds-scheme$='-hc'] .ui-sidenav-item[aria-current='page'] {
    outline: 2px solid var(--kds-color-on-surface);
    outline-offset: -2px;
}

.ui-sidenav-item:focus-visible {
    outline-offset: -2px;
}

.ui-sidenav-foot {
    padding-block-start: var(--kds-space-8);
    border-block-start: 1px solid var(--kds-color-divider);
}

@media (min-width: 52.5em) and (max-width: 74.99em) {
    .ui-sidenav-may-rail {
        padding-inline: var(--kds-space-4);
    }

    .ui-sidenav-may-rail > .ui-sidenav-head {
        padding-inline: 0;
    }

    .ui-sidenav-may-rail .ui-brand {
        justify-content: center;
    }

    .ui-sidenav-may-rail .ui-brand-names,
    .ui-sidenav-may-rail .ui-sidenav-group {
        display: none;
    }

    .ui-sidenav-may-rail .ui-sidenav-item {
        flex-direction: column;
        gap: 2px;
        min-block-size: 60px;
        justify-content: center;
        padding: 6px 2px;
        border-radius: var(--kds-radius-m);
        text-align: center;
    }

    .ui-sidenav-may-rail .ui-sidenav-label {
        flex: none;
        max-inline-size: 100%;
        font-size: var(--kds-type-caption-size);
        line-height: 1.25;
        overflow-wrap: anywhere;
    }

    .ui-sidenav-may-rail .ui-badge {
        position: absolute;
        inset-block-start: 4px;
        inset-inline-start: calc(50% + 6px);
    }
}

@media (forced-colors: active) {
    .ui-sidenav-item[aria-current='page'] {
        outline: 2px solid Highlight;
        outline-offset: -2px;
    }
}
</style>
