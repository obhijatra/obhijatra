<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { LiveReply } from '@/lib/api/types.gen';
import { w } from '@/polls/words';

defineProps<{ reply: LiveReply }>();
</script>

<template>
    <li :class="['p-reply', { 'p-reply-host': reply.from === 'host' }]">
        <p class="ui-caption">
            <strong>{{
                reply.from === 'host' ? reply.name || w('host') : reply.name || w('no_name')
            }}</strong>
            <span v-if="reply.from === 'host' && reply.name" class="ui-muted"> · {{ w('host') }}</span>
            <span v-if="reply.private" class="ui-muted"> · {{ w('only_you') }}</span>
            <span v-if="reply.state === 'waiting'" class="ui-muted"> · {{ w('item_waits') }}</span>
        </p>
        <p class="p-entry-text">{{ reply.text }}</p>
    </li>
</template>
