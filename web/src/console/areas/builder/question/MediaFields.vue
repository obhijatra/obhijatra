<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import { iconAdd, iconAudioFile, iconImage, iconVideocam } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { Item } from '../model/outline';
import { q } from '../words';
import { MEDIA } from './media';
import MediumField from './MediumField.vue';
import { useCells } from './opened';

// The picture, the sound and the film below the wording of a question, and a button for adding one.
const props = defineProps<{ item: Item }>();
const cells = useCells(() => props.item);

/** The one that somebody has just asked for: it has no file until one is chosen. */
const wanted = ref<string | null>(null);
const there = computed(() => MEDIA.filter((medium) => cells.text(medium)));
const absent = computed(() => MEDIA.filter((medium) => !cells.text(medium)));
const ICONS = { image: iconImage, audio: iconAudioFile, video: iconVideocam };

const fresh = useTemplateRef<{ choose(): void }[]>('fresh');
async function add(medium: string) {
    wanted.value = medium;
    await nextTick();
    fresh.value?.[0]?.choose();
}

/** The keyboard goes on where another one can be added, not to the top of the page. */
const button = useTemplateRef<HTMLElement>('button');
async function toButton() {
    await nextTick();
    if (!button.value?.parentElement?.contains(document.activeElement))
        button.value?.querySelector('button')?.focus();
}
</script>

<template>
    <MediumField v-for="medium in there" :key="medium" :item="item" :medium="medium" @removed="toButton" />
    <template v-for="medium in absent" :key="medium">
        <div v-if="medium === wanted" hidden>
            <MediumField ref="fresh" :item="item" :medium="medium" />
        </div>
    </template>
    <Menu
        v-if="absent.length"
        placement="below-start"
        :items="absent.map((id) => ({ id, label: q(`media_${id}`), icon: ICONS[id] }))"
        @choose="add"
    >
        <template #trigger="{ props: trigger }">
            <Button v-bind="trigger" kind="text" class="q-flush" :icon="iconAdd">{{ q('media_add') }}</Button>
        </template>
    </Menu>
</template>

<style>
.q-flush.ui-button {
    justify-self: start;
    margin-inline-start: calc(-1 * var(--kds-space-12));
}
</style>
