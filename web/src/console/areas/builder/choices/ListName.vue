<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import TextField from '@/ui/TextField.vue';
import { useEditor } from '../editor';
import { listsOf } from '../model/choices';
import { c } from '../words';

// Asks how a list is called. People who fill in the form never see it.
const props = defineProps<{ title: string; now?: string | undefined }>();
const emit = defineEmits<{ name: [name: string] }>();
const open = defineModel<boolean>('open', { required: true });
const editor = useEditor();
const form = useId();

const text = ref('');
const tried = ref(false);
watch(open, () => {
    text.value = props.now ?? '';
    tried.value = false;
});
// A name has no spaces; whoever types one gets what people write instead.
const name = computed(() => text.value.trim().replace(/\s+/g, '_'));
const problem = computed(() => {
    if (!name.value) return c('list_name_empty');
    if (name.value !== props.now && /['‘’]/.test(name.value)) return c('list_name_apostrophe');
    return name.value !== props.now && listsOf(editor.book).has(name.value) ? c('list_name_taken') : '';
});
function take() {
    tried.value = true;
    if (problem.value) return;
    open.value = false;
    emit('name', name.value);
}
</script>

<template>
    <Dialog v-model:open="open" :title="title">
        <form :id="form" @submit.prevent="take">
            <TextField
                v-model="text"
                autofocus
                autocapitalize="none"
                autocomplete="off"
                :label="c('list_name')"
                :hint="c('list_name_text')"
                :error="tried && problem ? problem : undefined"
            />
        </form>
        <template #actions>
            <Button kind="text" @click="open = false">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" :form="form">{{ common(now ? 'save' : 'add') }}</Button>
        </template>
    </Dialog>
</template>
