<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import type { Item } from '../model/outline';
import type { TypeInfo } from '../model/types';
import { lookName } from '../typeWords';
import { q } from '../words';
import { readLooks, withExtra, withLook, withOtherLooks } from './looks';
import { useCells } from './opened';

// How a question looks: what fits its type, in words, and everything else as it is written.
const props = defineProps<{ item: Item; info: TypeInfo }>();
const cells = useCells(() => props.item);
const text = computed(() => cells.text('appearance'));
const looks = computed(() => readLooks(props.info, text.value));
const write = (to: string) => cells.write('appearance', to);

const main = computed({
    get: () => looks.value.main,
    set: (to) => cells.choose('appearance', (before) => withLook(props.info, before, to)),
});
const options = computed(() => [
    { value: '', label: q('usual') },
    ...props.info.looks.map(({ value }) => ({ value, label: lookName(value) })),
]);
/** Somebody who knows the words of XLSForm can write one that is not offered. */
const byHand = ref(false);
</script>

<template>
    <Select
        v-if="info.looks.length"
        v-model="main"
        :label="q('set_appearance')"
        hide-label
        :options="options"
    />
    <Checkbox
        v-for="{ value, on } in looks.extras"
        :key="value"
        :label="lookName(value)"
        :model-value="on"
        @update:model-value="write(withExtra(text, value, $event))"
    />
    <!-- Read when the field is left: a word that is offered above would jump there while it is typed. -->
    <TextField
        v-if="looks.others || byHand || !info.looks.length"
        code
        dir="ltr"
        :label="q('other_looks')"
        :hint="q('other_looks_text')"
        :model-value="looks.others"
        @change="write(withOtherLooks(info, text, ($event.target as HTMLInputElement).value))"
    />
    <Button v-else kind="text" class="q-flush" @click="byHand = true">{{ q('other_looks_add') }}</Button>
</template>
