<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { toLatinDigits, toLocalDigits } from '@/lib/i18n';
import TextField from '@/ui/TextField.vue';

// A whole number, typed in the digits of either language. 0 stands for nothing where it may be left out, and −1 for
// something that is no number.
const props = defineProps<{
    label: string;
    hint?: string | undefined;
    error?: string | undefined;
    optional?: boolean | undefined;
}>();
const model = defineModel<number>({ required: true });
const text = ref('');

function read(): number {
    const plain = toLatinDigits(text.value).replace(/[\s,]/g, '');
    if (!plain) return props.optional ? 0 : -1;
    return /^\d{1,9}$/.test(plain) ? Number(plain) : -1;
}
watch(
    model,
    (n) => {
        if (n !== read() || !text.value) text.value = n > 0 ? toLocalDigits(String(n)) : '';
    },
    { immediate: true },
);
function typed(now: string) {
    text.value = now;
    model.value = read();
}
</script>

<template>
    <TextField
        width="s"
        inputmode="numeric"
        autocomplete="off"
        v-bind="{ label, hint, error, optional }"
        :model-value="text"
        @update:model-value="typed"
    />
</template>
