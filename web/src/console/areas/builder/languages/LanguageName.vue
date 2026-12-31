<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { useEditor } from '../editor';
import { addLanguage, languagesOf, renameLanguage, wordingsOf } from '../model/languages';
import { c } from '../words';
import LanguageField from './LanguageField.vue';

// Adds a language, or gives one another name. Before a form gets its second language, the wording that is there
// needs to say in which one it is.
const props = defineProps<{
    /** The language to rename; left out for a new one. */
    from?: { name: string | null } | undefined;
}>();
const emit = defineEmits<{ added: [name: string] }>();
const open = defineModel<boolean>('open', { required: true });
const editor = useEditor();
const form = useId();

const languages = computed(() => languagesOf(editor.book));
const names = computed(() => languages.value.flatMap((x) => x.name ?? []));
const nameless = computed(
    () => !props.from && languages.value[0]!.name === null && wordingsOf(editor.book).length > 0,
);

const first = ref('');
const text = ref('');
const tried = ref(false);
watch(open, () => {
    first.value = nameless.value ? languages.value[0]!.title : '';
    text.value = '';
    tried.value = false;
});
const problem = computed(() => (tried.value && !text.value ? c('language_choose') : undefined));
const problemFirst = computed(() => {
    if (!tried.value) return undefined;
    if (!first.value) return c('language_choose');
    return first.value === text.value ? c('language_twice') : undefined;
});

function take() {
    tried.value = true;
    if (!text.value || (nameless.value && (!first.value || first.value === text.value))) return;
    const name = text.value;
    const { from } = props;
    editor.change((book) => {
        if (from) return renameLanguage(book, from.name, name);
        return addLanguage(nameless.value ? renameLanguage(book, null, first.value) : book, name);
    });
    open.value = false;
    if (!from) emit('added', name);
}
</script>

<template>
    <Dialog v-model:open="open" :title="c(from ? 'language_rename' : 'language_add')">
        <form :id="form" class="ui-stack" @submit.prevent="take">
            <LanguageField
                v-if="nameless"
                v-model="first"
                autofocus
                :label="c('language_first')"
                :but="[]"
                :error="problemFirst"
            />
            <LanguageField
                v-model="text"
                :autofocus="!nameless"
                :label="c(from ? 'language_name' : 'language_new')"
                :hint="c('language_text')"
                :but="names"
                :error="problem"
            />
        </form>
        <template #actions>
            <Button kind="text" @click="open = false">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" :form="form">{{ common(from ? 'save' : 'add') }}</Button>
        </template>
    </Dialog>
</template>
