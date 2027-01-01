<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { iconAdd } from '@/ui/icons/icons';
import OwnNameField from './choices/OwnNameField.vue';
import { useEditor } from './editor';
import { addWritten, writtenNameProblem, writtenOf } from './model/entities';
import { useSession } from './session';
import WrittenList from './settings/WrittenList.vue';
import { c } from './words';

// The shared lists of the project into which the form writes rows.
const editor = useEditor();
const session = useSession();
const written = computed(() => writtenOf(editor.book));

const open = ref(false);
const form = useId();
const list = ref('');
const tried = ref(false);
watch(open, () => {
    list.value = '';
    tried.value = false;
});
const known = computed(() =>
    session.lists
        .filter((x) => !written.value.some((y) => y.list === x.name))
        .map((x) => ({ value: x.name, label: x.title || x.name, hint: x.name })),
);
const fits = (name: string) =>
    !writtenNameProblem(name, 'list') && !written.value.some((x) => x.list === name);
function add() {
    tried.value = true;
    if (!list.value) return;
    editor.change((book) => addWritten(book, list.value).book);
    open.value = false;
}
</script>

<template>
    <div class="ui-stack">
        <WrittenList v-for="x in written" :key="x.id" :written="x" />
        <div>
            <Button kind="tonal" :icon="iconAdd" @click="open = true">{{ c('rows_add') }}</Button>
        </div>
        <Dialog v-model:open="open" :title="c('rows_add')">
            <form :id="form" @submit.prevent="add">
                <OwnNameField
                    v-model="list"
                    autofocus
                    :label="c('rows_list')"
                    :hint="c('rows_list_text')"
                    :error="tried && !list ? c('rows_list_empty') : undefined"
                    :known="known"
                    :fits="fits"
                    :own="c('rows_list_new')"
                />
            </form>
            <template #actions>
                <Button kind="text" @click="open = false">{{ common('cancel') }}</Button>
                <Button kind="filled" type="submit" :form="form">{{ common('add') }}</Button>
            </template>
        </Dialog>
    </div>
</template>
