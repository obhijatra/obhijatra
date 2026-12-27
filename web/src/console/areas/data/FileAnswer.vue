<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import type { Field } from '@/lib/api/types.gen';
import { errorText, formatBytes } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { iconDownload } from '@/ui/icons/icons';
import { mediaOf } from './answers';
import { useForm } from './form';
import { d } from './words';

// A picture, a recording or another file that answers a question. Nothing of it is fetched before it
// comes into view; a sealed one is opened first.
const props = defineProps<{
    record: string;
    revision?: number | undefined;
    name: string;
    field: Field;
    type?: string | undefined;
    size?: number | undefined;
}>();
const { shape, records } = useForm();

const kind = computed(() => mediaOf(props.field, props.type));
const drawn = computed(() => /signature|draw|annotate/.test(props.field.appearance ?? ''));
const label = computed(() => shape.label(props.field.path));

const opened = ref<string | null>(null);
const failure = ref<string>();
let ownUrl = '';
watch(
    () => [props.name, props.revision] as const,
    async ([name, revision], _, onCleanup) => {
        URL.revokeObjectURL(ownUrl);
        failure.value = undefined;
        opened.value = records.fileAddress(props.record, name, revision);
        if (opened.value) return;
        let gone = false;
        onCleanup(() => (gone = true));
        try {
            const blob = await records.file(props.record, name, revision);
            if (!gone) opened.value = ownUrl = URL.createObjectURL(blob);
        } catch (e) {
            if (!gone) failure.value = errorText(e);
        }
    },
    { immediate: true },
);
onBeforeUnmount(() => URL.revokeObjectURL(ownUrl));
const about = computed(() => [props.name, props.size && formatBytes(props.size)].filter(Boolean).join(' · '));
const large = ref(false);
const broken = ref(false);
</script>

<template>
    <p v-if="failure" class="c-error" role="alert">{{ failure }}</p>
    <div v-else class="d-media">
        <template v-if="opened">
            <button
                v-if="kind === 'image' && !broken"
                type="button"
                :class="['d-picture ui-press', { 'd-drawn': drawn }]"
                :aria-label="d('picture_large', { question: label })"
                @click="large = true"
            >
                <img
                    :src="opened"
                    :alt="d('picture_of', { question: label })"
                    loading="lazy"
                    @error="broken = true"
                />
            </button>
            <audio v-else-if="kind === 'audio'" controls preload="none" :src="opened" :aria-label="label" />
            <video v-else-if="kind === 'video'" controls preload="none" :src="opened" :aria-label="label" />
        </template>
        <a v-if="opened" class="d-file-link ui-no-print" :href="opened" :download="name">
            {{ about }}
        </a>
        <p v-else class="ui-caption ui-muted">{{ about }}</p>
        <Dialog v-if="large" v-model:open="large" size="l" :title="label">
            <img
                :class="['d-large', { 'd-drawn': drawn }]"
                :src="opened!"
                :alt="d('picture_of', { question: label })"
            />
            <template #actions>
                <Button :icon="iconDownload" :href="opened!" :download="name">{{ d('save_file') }}</Button>
            </template>
        </Dialog>
    </div>
</template>

<style>
.d-media {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-4);
    inline-size: 100%;
}

.d-picture {
    display: block;
    max-inline-size: 100%;
    padding: 0;
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container);
    overflow: hidden;
    cursor: zoom-in;
}

.d-picture > img {
    display: block;
    min-inline-size: 6rem;
    max-inline-size: 100%;
    min-block-size: 4rem;
    max-block-size: 14rem;
    object-fit: contain;
}

/* Lines are drawn in dark ink on white, also when the page is dark. */
.d-drawn {
    background: #fff;
}

.d-media > audio,
.d-media > video {
    inline-size: min(24rem, 100%);
}

.d-media > video {
    max-block-size: 18rem;
}

.d-file-link {
    font-size: var(--kds-type-caption-size);
    overflow-wrap: anywhere;
}

.d-large {
    display: block;
    max-inline-size: 100%;
    max-block-size: 70vh;
    margin-inline: auto;
}
</style>
