<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, useId, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import { iconImage } from '@/ui/icons/icons';
import { useEditor } from '../editor';
import { named, takenNames } from '../question/media';
import { useSession } from '../session';
import { c } from '../words';

// The picture of a choice: chosen from a file, which goes along with the form.
const props = defineProps<{ choice: number; label: string; name: string }>();
const model = defineModel<string>({ required: true });
const editor = useEditor();
const session = useSession();
const id = useId();
const input = useTemplateRef<HTMLInputElement>('input');

const address = shallowRef<string | null>(null);
const missing = computed(() => !!model.value && !session.files.some((x) => x.name === model.value));
let gone = false;
onBeforeUnmount(() => (gone = true));
watch(
    () => [model.value, session.files.find((x) => x.name === model.value)] as const,
    async ([name]) => {
        const found = name ? await session.addressOf(name).catch(() => null) : null;
        if (!gone && name === model.value) address.value = found;
    },
    { immediate: true },
);

function chosen() {
    const file = input.value?.files?.[0];
    if (!file) return;
    input.value!.value = '';
    // Another picture that happens to have the same name must not take the place of the first.
    const cells = { role: 'choices', id: props.choice, key: 'image' } as const;
    const fresh = named(file, takenNames(session, editor.states, cells));
    session.addFiles([fresh]);
    model.value = fresh.name;
}
</script>

<template>
    <div class="choice-picture" role="group" :aria-labelledby="id">
        <span :id="id" class="ui-field-label">{{ label }}</span>
        <div class="choice-picture-line">
            <img v-if="address" :src="address" alt="" />
            <span v-if="model" class="choice-picture-name">
                {{ model }}
                <span v-if="missing" class="ui-muted">{{ c('picture_missing') }}</span>
            </span>
            <Button
                :icon="iconImage"
                :aria-label="c(model ? 'picture_change_of' : 'picture_choose_of', { name })"
                @click="input?.click()"
                >{{ c(model ? 'picture_change' : 'picture_choose') }}</Button
            >
            <Button
                v-if="model"
                kind="text"
                :aria-label="c('picture_remove_of', { name })"
                @click="model = ''"
                >{{ common('remove') }}</Button
            >
            <input ref="input" type="file" accept="image/*" hidden @change="chosen" />
        </div>
    </div>
</template>

<style>
.choice-picture-line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8) var(--kds-space-12);
}

.choice-picture-line > img {
    inline-size: 56px;
    block-size: 56px;
    border-radius: var(--kds-radius-s);
    background: var(--kds-color-surface-container);
    object-fit: contain;
}

.choice-picture-name {
    display: flex;
    flex-direction: column;
    overflow-wrap: anywhere;
}
</style>
