<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import { useForm } from './form';
import QuestionPicker from './QuestionPicker.vue';
import { d } from './words';

// Chooses the questions that have a column in the table, and how their answers are written.
const props = defineProps<{ chosen: readonly string[]; codes: boolean }>();
const emit = defineEmits<{ choose: [columns: string[], codes: boolean]; close: [] }>();
const { shape } = useForm();
const open = ref(true);
watch(open, (is) => is || emit('close'));

const picked = ref<ReadonlySet<string>>(new Set(props.chosen));
const words = ref<'words' | 'codes'>(props.codes ? 'codes' : 'words');

function done() {
    // In the order of the form, not of the clicks.
    const columns = shape.columns.map((f) => f.path).filter((p) => picked.value.has(p));
    emit('choose', columns, words.value === 'codes');
}
</script>

<template>
    <Dialog v-model:open="open" :title="d('columns')">
        <div class="ui-stack">
            <p class="ui-muted">{{ d('columns_text') }}</p>
            <SegmentedControl
                v-model="words"
                :label="d('answers_as')"
                :options="[
                    { value: 'words', label: d('answers_words') },
                    { value: 'codes', label: d('answers_codes') },
                ]"
            />
            <QuestionPicker v-model="picked" :fields="shape.columns" />
        </div>
        <template #actions="{ close }">
            <Button kind="text" @click="picked = new Set(shape.firstColumns)">{{
                d('columns_first')
            }}</Button>
            <Button kind="text" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" @click="done">{{ d('columns_do') }}</Button>
        </template>
    </Dialog>
</template>
