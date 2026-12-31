<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconClose } from '@/ui/icons/icons';
import TextField from '@/ui/TextField.vue';
import type { Detail } from './draft';
import { p } from './words';

// Facts about a person, such as the district they work in. Lists and limits compare with them.
const details = defineModel<Detail[]>({ required: true });
defineProps<{ error?: string | undefined; disabled?: boolean | undefined }>();
const add = () => details.value.push({ name: '', value: '' });

const box = useTemplateRef<HTMLElement>('box');
/** The last one takes its button along; the keyboard goes on with the one before, or with adding. */
async function drop(i: number) {
    details.value.splice(i, 1);
    if (i < details.value.length) return;
    await nextTick();
    const removes = box.value!.querySelectorAll<HTMLElement>('.c-detail .ui-icon-button');
    ([...removes].at(-1) ?? box.value!.querySelector<HTMLElement>(':scope > button'))?.focus();
}
</script>

<template>
    <fieldset ref="box" class="c-details" :disabled="disabled">
        <legend class="ui-label">{{ p('details') }}</legend>
        <p class="ui-caption ui-muted">{{ p('details_hint') }}</p>
        <div v-for="(d, i) in details" :key="i" class="c-detail">
            <TextField
                v-model="d.name"
                autocapitalize="off"
                autocomplete="off"
                spellcheck="false"
                :label="p('detail_name')"
                :placeholder="i ? undefined : p('detail_name_example')"
            />
            <TextField
                v-model="d.value"
                autocapitalize="off"
                autocomplete="off"
                spellcheck="false"
                :label="p('detail_value')"
                :placeholder="i ? undefined : p('detail_value_example')"
            />
            <IconButton
                :icon="iconClose"
                :label="d.name ? p('detail_remove', { name: d.name }) : common('remove')"
                @click="drop(i)"
            />
        </div>
        <p v-if="error" class="c-error" role="alert">{{ error }}</p>
        <Button kind="text" class="c-flush" :icon="iconAdd" :disabled="disabled" @click="add">{{
            p('detail_add')
        }}</Button>
    </fieldset>
</template>

<style>
.c-details {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-8);
}

.c-detail {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: var(--kds-space-8);
    inline-size: 100%;
}

.c-detail > .ui-field {
    flex: 1 1 7rem;
}
</style>
