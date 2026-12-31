<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconVisibilityOff } from '@/ui/icons/icons';
import BlockPanel from './BlockPanel.vue';
import { useEditor } from './editor';
import GroupPanel from './GroupPanel.vue';
import { isYes } from './model/outline';
import { removeItems, setValue, textFor } from './model/questions';
import { infoOf } from './model/types';
import Notes from './question/Notes.vue';
import { columnsShown, settingsOf } from './question/offered';
import { provideFields } from './question/opened';
import { problemsById } from './model/problems';
import PanelHead from './question/PanelHead.vue';
import QuestionCard from './question/QuestionCard.vue';
import { useSession } from './session';
import { q } from './words';

// The open item as people will see it, edited in place: a question, a group, a repeat or the block of another program.
// It takes what is open from the editor, so the page needs only this one component.
const editor = useEditor();
const session = useSession();
const item = computed(() => editor.item);
const info = computed(() => item.value && infoOf(item.value));
const text = (key: string) => (item.value ? textFor(editor.book, item.value, key) : '');

/** What was found in places that have no field: here nobody overlooks it. */
const loose = computed(() => {
    if (!item.value || !info.value) return [];
    const settings = settingsOf(item.value, info.value, (column) => !!text(column));
    const shown = columnsShown(item.value, info.value, settings);
    const all = problemsById(session.problems).get(item.value.id) ?? [];
    return all.filter(({ spot }) => !spot.list && !shown.has(spot.key ?? ''));
});

const panel = useTemplateRef<HTMLElement>('panel');
const fields = provideFields();
/** Puts the keyboard into the wording, or into the field for this key, such as "hint". */
function focus(key = 'label', language?: string | null) {
    if (fields.focus(key, language) || fields.focus('label', language)) return;
    panel.value?.querySelector<HTMLElement>('input:not([hidden]), textarea, select, button')?.focus();
}
defineExpose({ focus });

function takeIn() {
    const { id } = item.value!;
    editor.change((book) => setValue(book, id, 'disabled', ''));
}
function remove() {
    const { id } = item.value!;
    editor.change((book) => removeItems(book, [id]));
}
</script>

<template>
    <div v-if="item && info" ref="panel" class="q-panel">
        <PanelHead :item="item" :info="info" />
        <Notes :found="loose" />
        <Banner v-if="isYes(text('disabled'))" tone="neutral" :icon="iconVisibilityOff">
            {{ q('left_out') }}
            <template #actions>
                <Button kind="text" @click="takeIn">{{ q('take_in') }}</Button>
            </template>
        </Banner>
        <Banner v-if="item.kind === 'stray'" tone="warning">
            {{ q('stray') }}
            <template #actions>
                <Button kind="text" @click="remove">{{ q('stray_remove') }}</Button>
            </template>
        </Banner>
        <GroupPanel v-else-if="item.kind === 'group' || item.kind === 'repeat'" :item="item" />
        <BlockPanel v-else-if="item.kind === 'block'" :item="item" />
        <QuestionCard v-else :item="item" :info="info" />
    </div>
</template>

<style>
.q-panel {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--kds-space-12);
}

/* The question as it stands on a phone, on ground of its own. */
.q-card {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-16);
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}

[data-kds-scheme$='-hc'] .q-card {
    border: 2px solid var(--kds-color-outline);
}

@media (min-width: 60em) {
    .q-card {
        padding: var(--kds-space-24);
    }
}
</style>
