<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import TextField from '@/ui/TextField.vue';
import { isColumnName } from '../model/choices';
import { c } from '../words';

// Asks for the name of one more column, by which a rule can choose.
const emit = defineEmits<{ name: [name: string] }>();
const open = defineModel<boolean>('open', { required: true });
const form = useId();
const text = ref('');
const tried = ref(false);
watch(open, () => {
    text.value = '';
    tried.value = false;
});
const name = computed(() => text.value.trim().replace(/\s+/g, '_'));
const problem = computed(() => (isColumnName(name.value) ? undefined : c('column_name_bad')));
function take() {
    tried.value = true;
    if (problem.value) return;
    open.value = false;
    emit('name', name.value);
}
</script>

<template>
    <Dialog v-model:open="open" :title="c('column_add')">
        <form :id="form" @submit.prevent="take">
            <TextField
                v-model="text"
                autofocus
                autocapitalize="none"
                autocomplete="off"
                :label="c('column_name')"
                :hint="c('column_name_text')"
                :error="tried ? problem : undefined"
            />
        </form>
        <template #actions>
            <Button kind="text" @click="open = false">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" :form="form">{{ common('add') }}</Button>
        </template>
    </Dialog>
</template>
