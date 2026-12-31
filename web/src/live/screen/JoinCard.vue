<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveSession } from '@/lib/api/types.gen';
import QrCode from '@/ui/QrCode.vue';
import { spacedCode, toType } from '@/polls/room';
import { w } from '@/polls/words';

// How to join: large in the middle before anything is shown, small at the foot of the screen afterwards.
const props = defineProps<{ session: LiveSession; joined: number; small?: boolean | undefined }>();
const place = computed(() => toType(`${location.origin}/live`, props.session.spelled));
const link = computed(() => `${location.origin}/live/#${encodeURIComponent(props.session.code)}`);
</script>

<template>
    <div :class="['s-join', { 's-join-small': small }]">
        <QrCode :text="link" :label="w('scan_label', { address: place })" />
        <div class="s-join-text">
            <p class="s-join-how">{{ small ? place : w('scan_or', { address: place }) }}</p>
            <p class="s-join-code ui-num">{{ spacedCode(session.code) }}</p>
            <p v-if="!small && session.passcode" class="ui-muted">{{ w('passcode_asked') }}</p>
            <p v-if="!small" class="s-join-count">{{ w('joined_n', { n: joined }) }}</p>
        </div>
    </div>
</template>
