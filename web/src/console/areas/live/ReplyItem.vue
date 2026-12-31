<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { LiveItem } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Dialog from '@/ui/Dialog.vue';
import TextArea from '@/ui/TextArea.vue';
import { useSubmit } from '../../form';
import { useSession } from './session';
import { h } from './words';

// A written answer to a question, for everybody or only for the person who asked.
const props = defineProps<{ item: LiveItem; limit: number }>();
const emit = defineEmits<{ done: [] }>();
const session = useSession();
const text = ref('');
const only = ref(false);
const open = computed({ get: () => true, set: () => emit('done') });
const form = useSubmit(
    ['text'],
    async (attempt) => {
        await call('POST /api/v1/live/{session}/items/{item}/reply', {
            path: { session: session.id, item: props.item.id! },
            body: { text: text.value, private: only.value },
            attempt,
        });
        emit('done');
    },
    () => ({ text: text.value.trim() ? undefined : h('text_needed') }),
);
</script>

<template>
    <Dialog v-model:open="open" :title="h('reply')">
        <form id="reply-item" class="ui-stack" novalidate @submit.prevent="form.submit">
            <blockquote class="h-replied">{{ item.text }}</blockquote>
            <TextArea
                v-model="text"
                autofocus
                :rows="4"
                :limit="limit"
                :label="h('reply_text')"
                :error="form.errors['text']"
            />
            <Checkbox v-model="only" :label="h('reply_only')" />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions>
            <Button kind="filled" type="submit" form="reply-item" :busy="form.busy">{{
                h('reply_send')
            }}</Button>
        </template>
    </Dialog>
</template>

<style>
.h-replied {
    margin: 0;
    padding-inline-start: var(--kds-space-12);
    border-inline-start: 2px solid var(--kds-color-outline-variant);
    color: var(--kds-color-on-surface-variant);
    overflow-wrap: anywhere;
}
</style>
