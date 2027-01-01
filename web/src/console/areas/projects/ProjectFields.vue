<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useId } from 'vue';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { t } from '../../words';
import { COLOURS, type ProjectDraft } from './draft';

defineProps<{ errors: Readonly<Record<string, string | undefined>>; first?: boolean | undefined }>();
const draft = defineModel<ProjectDraft>({ required: true });
const name = useId();
</script>

<template>
    <TextField
        v-model="draft.name"
        :autofocus="first"
        autocomplete="off"
        :label="t('project_name')"
        :hint="t('project_name_hint')"
        :error="errors['name']"
    />
    <TextArea
        v-model="draft.description"
        optional
        :rows="2"
        :limit="2000"
        :label="t('project_about')"
        :hint="t('project_about_hint')"
        :error="errors['description']"
    />
    <fieldset class="c-colours">
        <legend class="ui-label">{{ t('colour') }}</legend>
        <p class="ui-caption ui-muted">{{ t('colour_hint') }}</p>
        <div>
            <label v-for="c in COLOURS" :key="c">
                <input v-model="draft.colour" type="radio" :name="name" :value="c" />
                <span class="c-colour">
                    <span :class="['c-mark', `c-mark-${c}`]" aria-hidden="true" />{{ t(`colour_${c}`) }}
                </span>
            </label>
        </div>
    </fieldset>
</template>

<style>
.c-colours > div {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8);
    margin-block-start: var(--kds-space-8);
}

.c-colours label {
    position: relative;
    cursor: pointer;
}

/* The real control lies unseen over the drawn one, which follows its state, as in ui/styles/choice.css. */
.c-colours input {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: inherit;
}

.c-colour {
    display: flex;
    align-items: center;
    min-block-size: var(--kds-size-target-min);
    padding-inline: var(--kds-space-12) var(--kds-space-16);
    border: 1px solid var(--kds-color-outline);
    border-radius: var(--kds-radius-s);
    font-size: var(--kds-type-label-size);
}

.c-colours input:checked + .c-colour {
    border-color: var(--kds-color-primary);
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
    font-weight: var(--kds-weight-strong);
    box-shadow: inset 0 0 0 1px var(--kds-color-primary);
}

.c-colours input:focus-visible + .c-colour {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: var(--kds-size-focus-offset);
}
</style>
