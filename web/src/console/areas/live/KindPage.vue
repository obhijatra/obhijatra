<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import Anchor from '@/ui/Anchor.vue';
import Icon from '@/ui/Icon.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { kindIcon, kindName } from '@/polls/kinds';
import { KINDS } from '@/polls/room';
import { useSession } from './session';
import { h } from './words';

// What can be added to a session.
const session = useSession();
/** The questions of the audience are there once. */
const asked = computed(() => session.room.interactions.some((i) => i.kind === 'questions'));
const kinds = computed(() => KINDS.filter((k) => k !== 'questions' || !asked.value));
</script>

<template>
    <PageHeader :title="h('add')" :note="h('add_text')" :above="session.above()" />
    <ul class="h-kinds">
        <li v-for="k in kinds" :key="k" class="h-kind ui-press">
            <Icon :icon="kindIcon(k)" class="h-kind-icon" />
            <div>
                <Anchor :to="session.at('add', k)" class="h-kind-name">{{ kindName(k) }}</Anchor>
                <p class="ui-caption ui-muted">{{ h(`about_${k}`) }}</p>
            </div>
        </li>
    </ul>
    <p v-if="asked" class="ui-muted c-way-on">{{ h('questions_once') }}</p>
</template>

<style>
.h-kinds {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 19rem), 1fr));
    gap: var(--kds-space-12);
    max-inline-size: 64rem;
}

.h-kind {
    display: flex;
    gap: var(--kds-space-16);
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}

.h-kind-icon {
    flex: none;
    margin-block-start: 1px;
    color: var(--kds-color-primary);
}

.h-kind-name {
    color: var(--kds-color-on-surface);
    font-weight: var(--kds-weight-strong);
    text-decoration: none;
}

/* The whole tile is the link. */
.h-kind-name::before {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
}

.h-kind-name:focus-visible {
    outline: none;
}

.h-kind-name:focus-visible::before {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
}
</style>
