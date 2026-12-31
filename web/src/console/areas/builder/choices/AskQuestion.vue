<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import Combobox from '@/ui/Combobox.vue';
import type { IconShape } from '@/ui/icons/shape';
import type { Option } from '@/ui/options';
import { c } from '../words';

// A button that asks for a question of the form, and is there again for the next one.
defineOptions({ inheritAttrs: false });
defineProps<{
    add: string;
    icon?: IconShape | undefined;
    label: string;
    options: readonly Option<number>[];
}>();
const emit = defineEmits<{ chosen: [id: number] }>();

const asking = ref(false);
const root = useTemplateRef<HTMLElement>('root');
async function ask(on: boolean) {
    asking.value = on;
    await nextTick();
    root.value?.querySelector<HTMLElement>(on ? 'input' : 'button')?.focus();
}
function escape(e: KeyboardEvent) {
    if (!asking.value || e.isComposing) return;
    e.stopPropagation();
    void ask(false);
}
function take(id: number | null) {
    if (id === null) return;
    emit('chosen', id);
    void ask(false);
}
</script>

<template>
    <div ref="root" class="ask-question" @keydown.esc="escape">
        <Combobox
            v-if="asking"
            :model-value="null"
            :label="label"
            :placeholder="c('belongs_choose')"
            :options="options"
            @update:model-value="take"
        />
        <Button v-else kind="text" :icon="icon" v-bind="$attrs" @click="ask(true)">{{ add }}</Button>
    </div>
</template>

<style>
.ask-question:has(input) {
    inline-size: 100%;
}
</style>
