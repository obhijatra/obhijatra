<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { call } from '@/lib/api/client';
import type { KeyOut, ProjectOut } from '@/lib/api/types.gen';
import { formatDate, formatList, formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconKey } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import { showSnack } from '@/ui/snackbar';
import { capName } from '../people/roles';
import { o } from './words';

// Keys that were not ended, each with what tells it from the others and what it may do. Whoever shows this has loaded
// the words of the people area, in which the rights are named.
const props = defineProps<{ keys: readonly KeyOut[]; projects: readonly ProjectOut[] }>();
const emit = defineEmits<{ ended: [] }>();

const over = (x: KeyOut) => x.expires_at <= Date.now();
function note(x: KeyOut): string {
    const project = x.project ? props.projects.find((y) => y.id === x.project)?.name : o('key_all_projects');
    return [
        project,
        // The moment is the end of the last day, so the day before it is meant.
        over(x)
            ? o('key_over', { when: formatDate(x.expires_at, 'short') })
            : o('key_until', { when: formatDate(x.expires_at - 1, 'short') }),
        x.last_used_at ? o('key_used', { when: formatRelative(x.last_used_at) }) : o('key_unused'),
        o('key_hint', { hint: x.hint }),
    ]
        .filter(Boolean)
        .join(' · ');
}

async function end(x: KeyOut) {
    const done = await confirm({
        title: o('key_end_title', { name: x.name }),
        text: o('key_end_text'),
        confirm: o('key_end'),
        danger: true,
        work: () => call('DELETE /api/v1/keys/{key}', { path: { key: x.id } }),
    });
    if (!done) return;
    showSnack(o('key_end_done'));
    emit('ended');
}
</script>

<template>
    <ul class="ui-list">
        <ListRow v-for="x in keys" :key="x.id" :icon="iconKey" :title="x.name">
            <template #note>
                {{ note(x) }}
                <span class="o-rights">{{ formatList(x.capabilities.map(capName)) }}</span>
            </template>
            <template #end>
                <Button kind="text" :aria-label="o('key_end_name', { name: x.name })" @click="end(x)">{{
                    o('key_end')
                }}</Button>
            </template>
        </ListRow>
    </ul>
</template>

<style>
.o-rights {
    display: block;
}
</style>
