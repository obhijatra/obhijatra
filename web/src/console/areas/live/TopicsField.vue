<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, ref } from 'vue';
import type { LiveLabel } from '@/lib/api/types.gen';
import { randomId } from '@/lib/uuid';
import Button from '@/ui/Button.vue';
import Field from '@/ui/Field.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconClose } from '@/ui/icons/icons';
import TextField from '@/ui/TextField.vue';
import { h } from './words';

// Names of groups for ideas, or of topics for questions.
defineProps<{
    label: string;
    hint: string;
    add: string;
    errors: Readonly<Record<string, string | undefined>>;
    /** "content.groups." */
    at: string;
}>();
const model = defineModel<LiveLabel[]>({ required: true });
const list = ref<HTMLElement>();
async function more() {
    model.value = [...model.value, { id: randomId(), name: '' }];
    await nextTick();
    [...(list.value?.querySelectorAll<HTMLInputElement>('input') ?? [])].at(-1)?.focus();
}
</script>

<template>
    <Field :label="label" group="group" optional :hint="hint">
        <ul ref="list" class="h-options">
            <li v-for="(l, i) in model" :key="l.id" class="h-option">
                <TextField
                    hide-label
                    autocomplete="off"
                    :label="h('topic_n', { n: i + 1 })"
                    :model-value="l.name"
                    :error="errors[`${at}${i}.name`]"
                    @update:model-value="
                        model = model.map((x) => (x.id === l.id ? { ...x, name: $event } : x))
                    "
                    @keydown.enter.prevent="more"
                />
                <IconButton
                    :icon="iconClose"
                    :label="h('topic_remove', { n: i + 1 })"
                    @click="model = model.filter((x) => x.id !== l.id)"
                />
            </li>
        </ul>
        <Button :icon="iconAdd" :disabled="model.length >= 20" @click="more">{{ add }}</Button>
    </Field>
</template>
