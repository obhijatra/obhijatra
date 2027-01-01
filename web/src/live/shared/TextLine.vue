<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { LiveItem } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n/format';
import { given, REACTIONS, reactionName } from '@/polls/reactions';
import { theirs, w } from '@/polls/words';
import Icon from '@/ui/Icon.vue';
import { iconArrowUpward, iconCheckCircle } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { r } from './words';

// A text that somebody wrote in a session, to be read only.
defineProps<{ item: LiveItem; label?: string | undefined }>();
</script>

<template>
    <li class="p-entry">
        <div class="p-entry-body">
            <p v-if="item.state === 'answered' || label" class="p-entry-marks">
                <StatusChip v-if="item.state === 'answered'" tone="success" :icon="iconCheckCircle">{{
                    w('answered_mark')
                }}</StatusChip>
                <span v-if="label" class="p-label" dir="auto" :lang="theirs">{{ label }}</span>
            </p>
            <p class="p-entry-text" dir="auto">{{ item.text }}</p>
            <div v-if="given(item.reactions).length" class="p-reactions">
                <span v-for="[x, n] in given(item.reactions)" :key="x" class="p-reaction"
                    ><span role="img" :aria-label="reactionName(x)">{{ REACTIONS[x] }}</span
                    ><span class="ui-num">{{ formatNumber(n) }}</span></span
                >
            </div>
            <ul v-if="item.replies?.length" class="p-replies">
                <li
                    v-for="a in item.replies"
                    :key="a.id"
                    :class="['p-reply', { 'p-reply-host': a.from === 'host' }]"
                >
                    <p class="ui-caption">
                        <strong>{{ a.from === 'host' ? w('host') : w('no_name') }}</strong>
                    </p>
                    <p class="p-entry-text" dir="auto">{{ a.text }}</p>
                </li>
            </ul>
        </div>
        <p v-if="item.up" class="p-shared-likes">
            <Icon :icon="iconArrowUpward" size="s" />
            <span class="ui-num" aria-hidden="true">{{ formatNumber(item.up) }}</span>
            <span class="ui-visually-hidden">{{ r('likes', { n: item.up }) }}</span>
        </p>
    </li>
</template>

<style>
.p-shared-likes {
    display: flex;
    flex: none;
    align-items: center;
    align-self: start;
    gap: var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
}
</style>
