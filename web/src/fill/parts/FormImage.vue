<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import Icon from '@/ui/Icon.vue';
import { iconImage } from '@/ui/icons/icons';
import { useFill } from '../context';
import { t } from '../wording';

// A picture that came with the form.
const props = defineProps<{ name: string; alt: string }>();
const fill = useFill();
const src = ref<string>();
const failed = ref(false);

watch(
    () => props.name,
    async (name) => {
        failed.value = false;
        try {
            const url = await fill.urlOf(name);
            if (name === props.name) src.value = url;
        } catch {
            failed.value = true;
        }
    },
    { immediate: true },
);
</script>

<template>
    <span v-if="failed" class="fill-missing">
        <Icon :icon="iconImage" size="s" /> {{ alt || t('file_missing', { name }) }}
    </span>
    <img v-else class="fill-image" :src="src" :alt="alt" @error="failed = src !== undefined" />
</template>

<style>
.fill-image {
    block-size: auto;
    border-radius: var(--kds-radius-s);
}

.fill-missing {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-8);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}
</style>
