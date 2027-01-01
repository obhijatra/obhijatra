<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, provide, ref } from 'vue';
import type { FormDefinition, FormSession, Question } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Checkbox from '@/ui/Checkbox.vue';
import Select from '@/ui/Select.vue';
import { Fill, FILL } from './context';
import { languageName, speechOf } from './language';
import type { TileSource } from './map/project';
import RecordNodes from './parts/RecordNodes.vue';
import './parts/turned.css';
import { t } from './wording';

// A record to read: every question that applied, with its answer. Give it a session in the mode "view".
const props = withDefaults(
    defineProps<{
        form: FormDefinition;
        session: FormSession;
        files: (name: string) => Promise<Blob | string | null>;
        tiles?: TileSource | null | undefined;
        /** The level of the headings of the first groups. */
        level?: number | undefined;
    }>(),
    { tiles: null, level: 2 },
);
defineSlots<{
    /** Beside each answer: a remark, a mark, a button to ask for a change. */
    beside?(props: { question: Question }): unknown;
}>();

const speech = computed(() => speechOf(props.form.languages, props.session.language));
const fill = new Fill({
    form: props.form,
    session: props.session,
    speech,
    files: props.files,
    maxFileBytes: 0,
    tiles: props.tiles,
    goOn: () => {},
    changed: () => {},
});
provide(FILL, fill);
onBeforeUnmount(() => fill.close());

const languages = computed(() => props.form.languages.filter((l) => l.name !== ''));
const all = ref(false);
</script>

<template>
    <div class="fill-record" :dir="fill.turned.value ? 'rtl' : undefined">
        <div class="fill-record-tools ui-no-print">
            <Select
                v-if="languages.length > 1"
                width="s"
                :label="t('form_language')"
                :options="languages.map((l) => ({ value: l.name, label: languageName(l.name) }))"
                :model-value="session.language"
                @update:model-value="$event && session.setLanguage($event)"
            />
            <Checkbox v-model="all" :label="t('show_unanswered')" />
        </div>
        <RecordNodes :nodes="session.nodes" :all="all" :level="level">
            <template v-if="$slots.beside" #beside="slot"><slot name="beside" v-bind="slot" /></template>
        </RecordNodes>
        <p v-if="!all && session.summary.answered === 0" class="ui-muted">{{ common('nothing_here') }}</p>
    </div>
</template>

<style>
.fill-record {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-24);
}

.fill-record-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: var(--kds-space-8) var(--kds-space-24);
}

.fill-record-tools > .ui-field {
    flex: 0 1 13rem;
}
</style>
