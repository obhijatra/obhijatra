<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { useSubmit } from '../../form';
import ChooseValues from './ChooseValues.vue';
import type { Clash } from './draft';
import { l } from './words';

// Somebody saved the same row first. Shows both values of each column that both changed. Mounted
// while it is on screen.
const props = defineProps<{
    name: string;
    clashes: readonly Clash[];
    save: (chosen: Record<string, string>) => Promise<unknown>;
}>();
const emit = defineEmits<{ close: [] }>();
const open = ref(true);
watch(open, () => emit('close'));
const chosen = ref<Record<string, string>>({});
const form = useSubmit([], () => props.save(chosen.value));
</script>

<template>
    <Dialog v-model:open="open" :title="l('meanwhile', { name })" :firm="form.busy">
        <form id="meanwhile" class="ui-stack-l" novalidate @submit.prevent="form.submit">
            <p>{{ l('meanwhile_text') }}</p>
            <ChooseValues v-model="chosen" :clashes="clashes" />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="form.busy" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" form="meanwhile" :busy="form.busy">{{
                l('clash_do')
            }}</Button>
        </template>
    </Dialog>
</template>
