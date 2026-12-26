<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { common } from '@/lib/i18n/common';
import Anchor from './Anchor.vue';
import Icon from './Icon.vue';
import { iconArrowBack, iconChevronRight } from './icons/icons';

// The pages above this one, not this page itself: its name is the heading just below. A phone shows
// only the nearest, as a way back.
defineProps<{ items: readonly { label: string; to: string }[] }>();
</script>

<template>
    <nav v-if="items.length" class="ui-crumbs" :aria-label="common('breadcrumbs')">
        <ol class="ui-crumbs-list">
            <li v-for="item in items" :key="item.to">
                <Icon :icon="iconArrowBack" size="s" class="ui-crumbs-back" />
                <Anchor :to="item.to">{{ item.label }}</Anchor>
                <Icon :icon="iconChevronRight" size="s" class="ui-crumbs-next" />
            </li>
        </ol>
    </nav>
</template>

<style>
.ui-crumbs-list {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

.ui-crumbs li {
    display: flex;
    align-items: center;
    min-inline-size: 0;
}

.ui-crumbs a {
    padding-block: var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
    text-decoration: none;
}

@media (hover: hover) {
    .ui-crumbs a:hover {
        color: var(--kds-color-link);
        text-decoration: underline;
    }
}

.ui-crumbs-next {
    margin-inline: 2px;
    color: var(--kds-color-outline);
}

.ui-crumbs-back {
    display: none;
    margin-inline-end: 6px;
}

@media (max-width: 37.49em) {
    .ui-crumbs li:not(:last-child),
    .ui-crumbs-next {
        display: none;
    }

    .ui-crumbs-back {
        display: block;
    }

    .ui-crumbs a {
        padding-block: var(--kds-space-12);
    }
}
</style>
