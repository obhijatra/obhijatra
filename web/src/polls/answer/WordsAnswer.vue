<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import Field from '@/ui/Field.vue';
import { iconAdd } from '@/ui/icons/icons';
import type { Asked, Value } from '../room';
import { w } from '../words';

// A word or a few for a word cloud: one line for each.
const props = defineProps<{
    asked: Asked;
    label: string;
    labelLang?: string | undefined;
    hideLabel?: boolean | undefined;
    error?: string | undefined;
    required?: boolean | undefined;
}>();
const model = defineModel<Value>({ required: true });
const box = useTemplateRef<HTMLElement>('box');
const words = computed(() => (model.value.words?.length ? model.value.words : ['']));
const most = computed(() => props.asked.content.entries ?? 3);
const length = computed(() => props.asked.content.length ?? 25);

function write(at: number, text: string) {
    model.value = { words: words.value.map((x, i) => (i === at ? text : x)) };
}

async function more() {
    model.value = { words: [...words.value, ''] };
    await nextTick();
    box.value?.querySelector<HTMLInputElement>('.ui-box:last-of-type input')?.focus();
}
</script>

<template>
    <Field
        v-slot="{ id }"
        group="group"
        v-bind="{ label, labelLang, hideLabel, error, required }"
        :hint="most > 1 ? w('words_hint', { n: most, length }) : w('word_hint', { length })"
    >
        <div :id="id" ref="box" class="l-words">
            <span v-for="(word, i) in words" :key="i" class="ui-box">
                <input
                    type="text"
                    autocomplete="off"
                    :maxlength="length"
                    :aria-label="most > 1 ? w('word_n', { n: i + 1 }) : w('word')"
                    :aria-invalid="error && i === 0 ? 'true' : undefined"
                    :value="word"
                    @input="write(i, ($event.target as HTMLInputElement).value)"
                />
            </span>
            <div v-if="words.length < most">
                <Button kind="text" :icon="iconAdd" @click="more">{{ w('word_more') }}</Button>
            </div>
        </div>
    </Field>
</template>

<style>
.l-words {
    display: grid;
    gap: var(--kds-space-8);
}
</style>
