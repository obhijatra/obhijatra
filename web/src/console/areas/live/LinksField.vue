<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, ref } from 'vue';
import type { LiveLink } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import Field from '@/ui/Field.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconClose } from '@/ui/icons/icons';
import TextField from '@/ui/TextField.vue';
import { h } from './words';

// Links in the menu of the participants, such as the programme or the slides.
defineProps<{ errors: Readonly<Record<string, string | undefined>> }>();
const model = defineModel<LiveLink[]>({ required: true });
const list = ref<HTMLElement>();
const put = (at: number, change: Partial<LiveLink>) =>
    (model.value = model.value.map((l, i) => (i === at ? { ...l, ...change } : l)));
async function more() {
    model.value = [...model.value, { text: '', url: '' }];
    await nextTick();
    [...(list.value?.querySelectorAll<HTMLInputElement>('input') ?? [])].at(-2)?.focus();
}
</script>

<template>
    <Field :label="h('links')" group="group" optional :hint="h('links_hint')" :error="errors['links']">
        <ul v-if="model.length" ref="list" class="h-links">
            <li v-for="(l, i) in model" :key="i" class="h-link">
                <TextField
                    autocomplete="off"
                    :label="h('link_text', { n: i + 1 })"
                    :model-value="l.text"
                    :error="errors[`links.${i}.text`]"
                    @update:model-value="put(i, { text: $event })"
                />
                <TextField
                    autocomplete="off"
                    type="url"
                    placeholder="https://"
                    :label="h('link_url', { n: i + 1 })"
                    :model-value="l.url"
                    :error="errors[`links.${i}.url`]"
                    @update:model-value="put(i, { url: $event })"
                />
                <IconButton
                    :icon="iconClose"
                    :label="h('link_remove', { n: i + 1 })"
                    @click="model = model.filter((_, x) => x !== i)"
                />
            </li>
        </ul>
        <Button :icon="iconAdd" :disabled="model.length >= 10" @click="more">{{ h('link_add') }}</Button>
    </Field>
</template>

<style>
.h-links {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
    margin-block-end: var(--kds-space-12);
}

.h-link {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: end;
    gap: var(--kds-space-8) var(--kds-space-4);
}

.h-link > .ui-field + .ui-field {
    grid-row: 2;
}
</style>
