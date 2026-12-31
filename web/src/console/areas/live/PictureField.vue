<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import Button from '@/ui/Button.vue';
import Field from '@/ui/Field.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconDelete, iconImage } from '@/ui/icons/icons';
import { pictureUrl } from '@/polls/room';
import { PICTURES, usePicture } from './picture';
import { h } from './words';

// A picture that stands with a question.
defineProps<{ error?: string | undefined }>();
const model = defineModel<string>({ default: '' });
const input = ref<HTMLInputElement>();
const upload = usePicture(model, 1600);
</script>

<template>
    <Field v-slot="{ attrs }" :label="h('picture')" optional :error="error ?? upload.wrong">
        <input
            ref="input"
            class="ui-visually-hidden"
            type="file"
            tabindex="-1"
            :accept="PICTURES"
            v-bind="attrs"
            @change="upload.chosen"
        />
        <div v-if="model" class="h-picture-line">
            <img class="h-picture-view" :src="pictureUrl(model)" :alt="h('picture')" />
            <IconButton :icon="iconDelete" :label="h('picture_remove')" @click="model = ''" />
        </div>
        <div v-else>
            <Button :icon="iconImage" :busy="upload.busy" @click="input?.click()">{{
                h('picture_choose')
            }}</Button>
        </div>
    </Field>
</template>

<style>
.h-picture-line {
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
}

.h-picture-view {
    max-block-size: 10rem;
    border-radius: var(--kds-radius-m);
}
</style>
