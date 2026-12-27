<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { AuditEntry, RoleOut } from '@/lib/api/types.gen';
import { common, formatDate, formatTime, toLocalDigits } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { t } from '../../words';
import { p } from '../people/words';
import { actionName, actorName } from './actions';
import { detailsOf } from './details';

// Everything the log knows about one entry. What there are no words for stands below as the server
// noted it down, for whoever has to find out exactly what happened. Mounted while it is on screen.
const props = defineProps<{ entry: AuditEntry; project: string; roles: readonly RoleOut[] }>();
const emit = defineEmits<{ close: [] }>();
const open = ref(true);
watch(open, () => emit('close'));

const details = computed(() => detailsOf(props.entry, props.roles));
const lines = computed(() => {
    const e = props.entry;
    return [
        [p('entry'), toLocalDigits(String(e.seq))],
        [p('when'), `${formatDate(e.at)}, ${formatTime(e.at)}`],
        [p('actor'), actorName(e)],
        [p('object'), e.object_name],
        [t('project'), props.project],
        ...details.value.lines,
        [p('from_address'), e.ip],
    ].filter(([, value]) => value);
});
</script>

<template>
    <Dialog v-model:open="open" :title="actionName(entry.action)">
        <dl class="c-facts">
            <div v-for="[name, value] in lines" :key="name">
                <dt>{{ name }}</dt>
                <dd>{{ value }}</dd>
            </div>
        </dl>
        <section v-if="details.technical.length" class="c-technical" aria-labelledby="c-technical">
            <h3 id="c-technical" class="ui-label">{{ p('technical') }}</h3>
            <p class="ui-caption ui-muted">{{ p('technical_text') }}</p>
            <dl class="c-facts" translate="no">
                <div v-for="[name, value] in details.technical" :key="name">
                    <dt>
                        <code>{{ name }}</code>
                    </dt>
                    <dd>
                        <code>{{ value }}</code>
                    </dd>
                </div>
            </dl>
        </section>
        <template #actions="{ close }">
            <Button kind="filled" @click="close">{{ common('close') }}</Button>
        </template>
    </Dialog>
</template>

<style>
.c-technical {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    margin-block-start: var(--kds-space-24);
}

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
