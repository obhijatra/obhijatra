<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { LiveReply } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import { w } from '@/polls/words';
import type { MyReply } from '../mine';
import FateLine from './FateLine.vue';

// A reply to a question. One's own is there from the moment it was sent, with what became of it.
defineProps<{ reply: Partial<LiveReply> & { text: string }; own?: MyReply | undefined }>();
defineEmits<{ remove: []; again: [] }>();
</script>

<template>
    <li :class="['p-reply', { 'p-reply-host': reply.from === 'host' }]">
        <p class="ui-caption">
            <strong
                ><bdi>{{ reply.name || (reply.from === 'host' ? w('host') : w('no_name')) }}</bdi></strong
            >
            <span v-if="reply.from === 'host' && reply.name" class="ui-muted"> · {{ w('host') }}</span>
            <span v-if="own" class="ui-muted"> · {{ w('yours') }}</span>
            <span v-if="reply.private" class="ui-muted"> · {{ w('only_you') }}</span>
            <span v-if="own?.state === 'waiting'" class="ui-muted"> · {{ w('item_waits') }}</span>
            <span v-if="own?.state === 'dismissed'" class="ui-muted"> · {{ w('item_dismissed') }}</span>
        </p>
        <p class="p-entry-text" dir="auto">{{ reply.text }}</p>
        <template v-if="own">
            <FateLine v-if="own.fate !== 'sent'" :fate="own.fate" :code="own.code" />
            <Button v-if="own.fate === 'refused'" kind="text" @click="$emit('again')">{{
                w('write_again')
            }}</Button>
            <Button v-if="own.fate !== 'sending'" kind="danger-text" @click="$emit('remove')">{{
                w('reply_remove')
            }}</Button>
        </template>
    </li>
</template>
