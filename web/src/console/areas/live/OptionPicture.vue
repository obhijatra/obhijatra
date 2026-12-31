<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import Spinner from '@/ui/Spinner.vue';
import { PICTURES, usePicture } from './picture';
import { h } from './words';

// Chooses the picture of an option. It has no button of its own: the menu of the option opens it.
defineProps<{ label: string }>();
const emit = defineEmits<{ done: [id: string] }>();
const input = ref<HTMLInputElement>();
const made = ref<string>();
const upload = usePicture(made, 800);
// At once: whoever waits for the picture saves the poll in the same moment.
watch(
    made,
    (id) => {
        if (id) emit('done', id);
        made.value = undefined;
    },
    { flush: 'sync' },
);
defineExpose({ choose: () => input.value?.click() });
</script>

<template>
    <input
        ref="input"
        class="ui-visually-hidden"
        type="file"
        tabindex="-1"
        :aria-label="label"
        :accept="PICTURES"
        @change="upload.chosen"
    />
    <p v-if="upload.busy" class="ui-caption ui-muted h-option-wrong h-option-sending" role="status">
        <Spinner />{{ h('picture_sending') }}
    </p>
    <p v-else-if="upload.wrong" class="c-error h-option-wrong" role="alert">{{ upload.wrong }}</p>
</template>

<style>
.h-option-wrong {
    flex-basis: 100%;
}

.h-option-sending {
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
}
</style>
