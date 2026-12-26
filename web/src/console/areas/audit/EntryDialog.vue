<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { AuditEntry } from '@/lib/api/types.gen';
import { common, formatDate, formatTime } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { t } from '../../words';
import { p } from '../people/words';
import { actionName, actorName } from './actions';

// Everything the log knows about one entry. The details are the server's own words, for whoever has
// to find out exactly what happened. Mounted while it is on screen.
const props = defineProps<{ entry: AuditEntry; project: string }>();
const emit = defineEmits<{ close: [] }>();
const open = ref(true);
watch(open, () => emit('close'));

const lines = computed(() => {
    const e = props.entry;
    return [
        [p('entry'), String(e.seq)],
        [p('when'), `${formatDate(e.at)}, ${formatTime(e.at)}`],
        [p('actor'), actorName(e)],
        [p('object'), e.object_name],
        [t('project'), props.project],
        [p('from_address'), e.ip],
    ].filter(([, value]) => value);
});
const details = computed(() => {
    const d = props.entry.details;
    if (!d || typeof d !== 'object') return [];
    return Object.entries(d).map(([k, v]) => [k, typeof v === 'object' ? JSON.stringify(v) : String(v)]);
});
</script>

<template>
    <Dialog v-model:open="open" :title="actionName(entry.action)">
        <dl class="c-facts">
            <div v-for="[name, value] in lines" :key="name">
                <dt>{{ name }}</dt>
                <dd>{{ value }}</dd>
            </div>
            <div v-for="[name, value] in details" :key="name">
                <dt>
                    <code>{{ name }}</code>
                </dt>
                <dd>
                    <code>{{ value }}</code>
                </dd>
            </div>
        </dl>
        <template #actions="{ close }">
            <Button kind="filled" @click="close">{{ common('close') }}</Button>
        </template>
    </Dialog>
</template>

<style>
.c-facts {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
}

/* Where there is no room beside the name, the value goes below it. */
.c-facts > div {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--kds-space-16);
}

.c-facts dt {
    flex: 0 0 8.5rem;
    color: var(--kds-color-on-surface-variant);
}

.c-facts dd {
    flex: 1 1 7rem;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}
</style>
