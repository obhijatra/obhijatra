<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { LiveInteraction, LiveItem } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import TextArea from '@/ui/TextArea.vue';
import { useSubmit } from '../../form';
import { useSession } from './session';
import { h } from './words';

// Corrects the text of an entry, for example to take out a name that somebody has mentioned.
const props = defineProps<{ item: LiveItem; poll: LiveInteraction }>();
const emit = defineEmits<{ done: [] }>();
const session = useSession();
const text = ref(props.item.text);
const open = computed({ get: () => true, set: () => emit('done') });
const form = useSubmit(
    ['text'],
    async (attempt) => {
        await call('POST /api/v1/live/{session}/items', {
            path: { session: session.id },
            body: { do: 'edit', ids: [props.item.id!], seen: [], to: '', text: text.value },
            attempt,
        });
        emit('done');
    },
    () => ({ text: text.value.trim() ? undefined : h('text_needed') }),
);
</script>

<template>
    <Dialog v-model:open="open" :title="h('edit_item')">
        <form id="edit-item" class="ui-stack" novalidate @submit.prevent="form.submit">
            <TextArea
                v-model="text"
                autofocus
                :rows="4"
                :limit="poll.content.length ?? 300"
                :label="h('item_text')"
                :hint="h('edit_item_hint')"
                :error="form.errors['text']"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions>
            <Button kind="filled" type="submit" form="edit-item" :busy="form.busy">{{
                h('save_item')
            }}</Button>
        </template>
    </Dialog>
</template>
