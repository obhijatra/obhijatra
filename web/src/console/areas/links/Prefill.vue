<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { ListOut, Schema } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconAdd, iconClose } from '@/ui/icons/icons';
import IconButton from '@/ui/IconButton.vue';
import Select from '@/ui/Select.vue';
import { questionAt, questionsOnce } from '../forms/schema';
import { l } from './words';

// Which questions begin with what the list says about the person.
const props = defineProps<{ list: ListOut; schema: Schema | null; error?: string | undefined }>();
const model = defineModel<Record<string, string>>({ required: true });

const questions = computed(() =>
    questionsOnce(props.schema).map((f) => ({ value: f.path, label: questionAt(f.path, props.schema) })),
);
const sources = computed(() => [
    { value: 'label', label: l('prop_label') },
    { value: 'name', label: l('prop_name') },
    ...props.list.properties.map((p) => ({ value: p, label: p })),
]);
const rows = computed(() => Object.entries(model.value));
/**
 * What a new version of the form, or a change of the list, has taken away. Such a row does not stop anybody from
 * saving something else. A question that people cannot change any more still gets its answer.
 */
const noQuestion = (path: string) =>
    props.schema?.fields.some((f) => f.path === path && f.kind === 'value')
        ? undefined
        : l('prefill_no_question');
const noSource = (from: string) =>
    sources.value.some((s) => s.value === from) ? undefined : l('prefill_no_source');
const broken = computed(() => rows.value.some(([path, from]) => noQuestion(path) || noSource(from)));
const left = (own: string) => [
    ...questions.value.filter((q) => q.value === own || !(q.value in model.value)),
    ...(own && !noQuestion(own) && !questions.value.some((q) => q.value === own)
        ? [{ value: own, label: questionAt(own, props.schema) }]
        : []),
];

function put(at: number, path: string, from: string) {
    model.value = Object.fromEntries(rows.value.map((r, i) => (i === at ? [path, from] : r)));
}
/** The next question, and the property that has its name, if there is one. */
function add() {
    const like = ({ value }: { value: string }) => props.list.properties.includes(value.split('/').at(-1)!);
    const q = left('').find(like) ?? left('')[0];
    if (!q) return;
    const name = q.value.split('/').at(-1)!;
    model.value = { ...model.value, [q.value]: like(q) ? name : 'label' };
}
const drop = (path: string) => (model.value = Object.fromEntries(rows.value.filter(([p]) => p !== path)));
</script>

<template>
    <fieldset class="ui-stack">
        <legend class="ui-label">{{ l('prefill') }}</legend>
        <p class="ui-caption ui-muted">{{ l('prefill_text') }}</p>
        <Banner v-if="error && !broken" tone="error">{{ error }}</Banner>
        <div v-for="([path, from], i) in rows" :key="i" class="c-row">
            <Select
                :label="l('prefill_question')"
                :options="left(path)"
                :hint="error ? undefined : noQuestion(path)"
                :error="error ? noQuestion(path) : undefined"
                :model-value="path"
                @update:model-value="$event && put(i, $event, from)"
            />
            <Select
                :label="l('prefill_from')"
                :options="sources"
                :hint="error ? undefined : noSource(from)"
                :error="error ? noSource(from) : undefined"
                :model-value="from"
                @update:model-value="$event && put(i, path, $event)"
            />
            <IconButton
                :icon="iconClose"
                :label="l('prefill_drop', { question: questionAt(path, schema) })"
                @click="drop(path)"
            />
        </div>
        <div v-if="left('').length">
            <Button :icon="iconAdd" @click="add">{{ l('prefill_add') }}</Button>
        </div>
    </fieldset>
</template>
