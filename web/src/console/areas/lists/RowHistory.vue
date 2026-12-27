<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { ListRowStep } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconWarning } from '@/ui/icons/icons';
import { useProject } from '../../project';
import { columnName, valueOf } from './list';
import ValueList from './ValueList.vue';
import { l } from './words';

// What happened to a row, the newest first.
const props = defineProps<{ steps: readonly ListRowStep[]; more: boolean; busy: boolean }>();
defineEmits<{ older: [] }>();
const { can, at } = useProject();

function did(s: ListRowStep): string {
    const name = s.by_name || l('somebody');
    if (s.action === 'assign')
        return s.owner
            ? l('did_assign', { name, to: s.owner_name || l('somebody') })
            : l('did_unassign', { name });
    const key = `did_${s.action}`;
    return l.has(key) ? l(key, { name }) : l('did_update', { name });
}
const source = (s: ListRowStep) =>
    s.source === 'record' ? l('from_record') : s.source === 'import' ? l('from_import') : l('from_person');

/** What became of each column that a step wrote. The step before it is the next one in the list. */
function changes(s: ListRowStep, i: number): { name: string; text: string }[] {
    const old = props.steps[i + 1];
    return s.changed.map((c) => {
        const after = valueOf(s, c) || l('blank');
        const before = old ? valueOf(old, c) : '';
        return { name: columnName(c), text: old && before ? l('was_becomes', { before, after }) : after };
    });
}
</script>

<template>
    <ol class="c-history">
        <li v-for="(s, i) in steps" :key="s.version" class="ui-stack-s">
            <p class="ui-strong">{{ did(s) }}</p>
            <p class="ui-caption ui-muted">
                {{ formatDateTime(s.at) }} · {{ source(s) }}
                <template v-if="s.submission && can('submission.read')">
                    · <Anchor :to="at('data', 'record', s.submission)">{{ l('record_open') }}</Anchor>
                </template>
            </p>
            <ValueList v-if="s.changed.length" :values="changes(s, i)" />
            <p v-for="c in s.clashes" :key="c.property" class="c-history-note">
                <Icon :icon="iconWarning" size="s" />
                <span>{{
                    l('clash_note', {
                        column: columnName(c.property),
                        stored: c.stored || l('blank'),
                        arrived: c.arrived || l('blank'),
                    })
                }}</span>
            </p>
            <p v-if="s.parallel" class="ui-caption">{{ l('parallel') }}</p>
        </li>
    </ol>
    <div v-if="more">
        <Button kind="text" class="c-flush" :busy="busy" @click="$emit('older')">{{
            l('history_more')
        }}</Button>
    </div>
</template>

<style>
.c-history {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    padding: 0;
    list-style: none;
}

.c-history > li {
    padding-inline-start: var(--kds-space-16);
    border-inline-start: 2px solid var(--kds-color-divider);
}

.c-history-note {
    display: flex;
    gap: var(--kds-space-8);
    font-size: var(--kds-type-label-size);
}
</style>
