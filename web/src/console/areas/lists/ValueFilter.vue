<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { l } from './words';

// Asks which rows to show by the value in one column. Mounted while it is on screen.
const props = defineProps<{ columns: readonly string[] }>();
const emit = defineEmits<{ close: []; choose: [column: string, value: string] }>();

const open = ref(true);
watch(open, () => emit('close'));
const column = ref(props.columns[0]!);
const value = ref('');

function choose() {
    if (value.value.trim()) emit('choose', column.value, value.value.trim());
    open.value = false;
}
</script>

<template>
    <Dialog v-model:open="open" size="s" :title="l('only_value_title')">
        <form id="value-filter" class="ui-stack-l" novalidate @submit.prevent="choose">
            <Select
                v-model="column"
                :label="l('column')"
                :options="columns.map((x) => ({ value: x, label: x }))"
            />
            <TextField v-model="value" :label="l('only_value_what')" :hint="l('only_value_hint')" />
        </form>
        <template #actions="{ close }">
            <Button kind="text" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" form="value-filter">{{ l('only_show') }}</Button>
        </template>
    </Dialog>
</template>
