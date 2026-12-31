<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import BottomNav from './BottomNav.vue';
import Brand from './Brand.vue';
import Icon from './Icon.vue';
import { iconMenu } from './icons/icons';
import Modal from './Modal.vue';
import type { NavItem } from './nav';
import SideNav from './SideNav.vue';
import { RAIL, useMediaQuery } from './use/media';

// The frame around every page of the console. The navigation is a column on a wide screen, a rail of
// icons on a middle one, and on a phone a bar at the foot with the first four places and "Menu" for
// all of them. Slots: "account" (the signed-in person, at the foot of the navigation) and the page.
const props = defineProps<{
    items: readonly NavItem[];
    /** The product's name in the current language. */
    product: string;
    /** The organisation or office this server belongs to. */
    site: string;
    /** The page needs the width: the navigation is a rail on a wide screen as well. */
    rail?: boolean | undefined;
}>();
const main = useTemplateRef<HTMLElement>('main');
const drawer = ref(false);
const first = computed(() => props.items.slice(0, 4));
const middle = useMediaQuery(RAIL);
const railed = computed(() => middle.value || props.rail);
</script>

<template>
    <div :class="['ui-console', { 'ui-console-railed': railed }]">
        <a class="ui-skip ui-no-print" href="#main" @click.prevent="main?.focus()">{{
            common('skip_to_content')
        }}</a>
        <header class="ui-console-side">
            <SideNav :label="common('main_navigation')" :items="items" :rail="railed">
                <template #head>
                    <Brand :product="product" :site="site" />
                </template>
                <template v-if="$slots.account" #foot><slot name="account" /></template>
            </SideNav>
        </header>
        <header class="ui-console-top">
            <span class="ui-title-s">{{ product }}</span>
            <span class="ui-console-site">{{ site }}</span>
        </header>
        <main id="main" ref="main" class="ui-console-main" tabindex="-1"><slot /></main>
        <BottomNav class="ui-console-bottom" :label="common('main_navigation')" :items="first">
            <template #end>
                <button
                    type="button"
                    class="ui-bottomnav-item"
                    aria-haspopup="dialog"
                    :aria-expanded="drawer"
                    @click="drawer = true"
                >
                    <span class="ui-bottomnav-icon"><Icon :icon="iconMenu" /></span>
                    <span class="ui-bottomnav-label">{{ common('menu') }}</span>
                </button>
            </template>
        </BottomNav>
        <Modal v-model:open="drawer" shape="drawer" :label="common('main_navigation')">
            <SideNav :label="common('main_navigation')" :items="items" @go="drawer = false">
                <template #head>
                    <Brand :product="product" :site="site" />
                </template>
                <template v-if="$slots.account" #foot><slot name="account" /></template>
            </SideNav>
        </Modal>
    </div>
</template>

<style>
.ui-skip {
    position: fixed;
    inset-block-start: var(--kds-space-8);
    inset-inline-start: var(--kds-space-8);
    z-index: 60;
    padding: var(--kds-space-12) var(--kds-space-16);
    border-radius: var(--kds-radius-s);
    background: var(--kds-color-inverse-surface);
    color: var(--kds-color-inverse-on-surface);
}

.ui-skip:not(:focus) {
    transform: translateY(-200%);
}

.ui-console {
    display: grid;
    grid-template-columns: var(--kds-size-side-nav) minmax(0, 1fr);
}

.ui-console-side {
    position: sticky;
    inset-block-start: 0;
    align-self: start;
    block-size: 100vh;
    block-size: 100dvh;
    border-inline-end: 1px solid var(--kds-color-divider);
    background: var(--kds-elevation-e1-surface);
}

.ui-console-main {
    min-inline-size: 0;
    max-inline-size: 96rem;
    padding: var(--kds-space-24) var(--ui-gutter) var(--kds-space-64);
}

.ui-console-top,
.ui-console-bottom.ui-bottomnav {
    display: none;
}

.ui-console-railed {
    grid-template-columns: 6rem minmax(0, 1fr);
}

@media (max-width: 52.49em) {
    .ui-console {
        display: block;
    }

    .ui-console-side {
        display: none;
    }

    .ui-console-top {
        display: flex;
        align-items: center;
        gap: var(--kds-space-12);
        min-block-size: 52px;
        padding-block-start: env(safe-area-inset-top);
        padding-inline: var(--ui-gutter);
        border-block-end: 1px solid var(--kds-color-divider);
    }

    .ui-console-site {
        overflow: hidden;
        margin-inline-start: auto;
        color: var(--kds-color-on-surface-variant);
        font-size: var(--kds-type-caption-size);
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    .ui-console-main {
        padding-block: var(--kds-space-16) calc(var(--ui-bottom-bar, 64px) + var(--kds-space-32));
    }

    .ui-console-bottom.ui-bottomnav {
        display: flex;
    }
}

@media print {
    .ui-console {
        display: block;
    }

    .ui-console-side,
    .ui-console-top,
    .ui-console-bottom.ui-bottomnav {
        display: none;
    }

    .ui-console-main {
        padding: 0;
    }
}
</style>
