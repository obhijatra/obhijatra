<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick } from 'vue';
import type { Repeat, RepeatInstance } from '@/engine/types';
import Button from '@/ui/Button.vue';
import { iconAdd, iconDelete } from '@/ui/icons/icons';
import { useFill } from '../context';
import { elementOf, entryName, entryTitle } from '../tree';
import { t } from '../wording';
import { removeEntry } from './entries';
import { FormText } from './FormText';
import NodeList from './NodeList.vue';

// A repeat on a screen it shares with other questions: every entry is open.
const props = defineProps<{ repeat: Repeat; level: number }>();
const fill = useFill();

async function add() {
    const entry = props.repeat.add();
    fill.changed();
    await nextTick();
    document.getElementById(`${elementOf(entry)}-label`)?.focus();
}

async function remove(entry: RepeatInstance) {
    if (!(await removeEntry(fill, entry))) return;
    await nextTick();
    document.getElementById(`${elementOf(props.repeat)}-add`)?.focus();
}
</script>

<template>
    <section class="fill-group" :aria-labelledby="`${elementOf(repeat)}-label`">
        <component
            :is="`h${level}`"
            :id="`${elementOf(repeat)}-label`"
            class="ui-title-s fill-title"
            v-bind="fill.speech.value"
            :dir="fill.dirOf(repeat)"
        >
            <FormText :text="repeat.label?.plain ? repeat.label : entryName(repeat)" />
        </component>
        <section
            v-for="entry in repeat.instances"
            :key="entry.id"
            class="fill-entry"
            :aria-labelledby="`${elementOf(entry)}-label`"
        >
            <header class="fill-entry-head">
                <component
                    :is="`h${Math.min(level + 1, 6)}`"
                    :id="`${elementOf(entry)}-label`"
                    class="ui-title-s"
                    tabindex="-1"
                    >{{ entryTitle(entry) }}</component
                >
                <Button
                    v-if="repeat.canChange"
                    kind="danger-text"
                    :icon="iconDelete"
                    :aria-label="t('entry_delete', { title: entryTitle(entry) })"
                    @click="remove(entry)"
                    >{{ t('entry_remove') }}</Button
                >
            </header>
            <NodeList :nodes="entry.children" :level="level + 2" />
        </section>
        <Button
            v-if="repeat.canChange"
            :id="`${elementOf(repeat)}-add`"
            kind="tonal"
            :icon="iconAdd"
            @click="add"
        >
            {{ t('entry_add', { label: entryName(repeat) }) }}
        </Button>
    </section>
</template>

<style>
.fill-entry {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-16);
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}

[data-kds-scheme$='-hc'] .fill-entry {
    border: 2px solid var(--kds-color-outline);
}

.fill-entry-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
}
</style>
