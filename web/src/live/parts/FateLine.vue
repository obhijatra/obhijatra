<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import StatusChip from '@/ui/StatusChip.vue';
import { iconCheckCircle, iconError, iconSchedule, iconSync, iconWarning } from '@/ui/icons/icons';
import { w } from '@/polls/words';
import { useHere } from '../here';
import type { Fate } from '../mine';
import { whyNot } from '../wording';

// Where something is that the participant did: on its way, there, or not taken and why.
const props = defineProps<{
    fate?: Fate | undefined;
    code?: string | undefined;
    /** Only a change was not taken; what was there before counts. */
    counts?: boolean | undefined;
}>();
const { follower } = useHere();
const line = computed(() => {
    switch (props.fate) {
        case 'sending':
            return follower.link.value === 'lost'
                ? { tone: 'warning' as const, icon: iconSchedule, text: w('fate_waiting') }
                : { tone: 'info' as const, icon: iconSync, text: w('fate_sending') };
        case 'sent':
            return { tone: 'success' as const, icon: iconCheckCircle, text: w('fate_sent') };
        case 'late':
            return {
                tone: 'warning' as const,
                icon: iconWarning,
                text: w(props.counts ? 'fate_late_change' : 'fate_late'),
            };
        case 'refused':
            return { tone: 'error' as const, icon: iconError, text: whyNot(props.code) };
    }
    return null;
});
</script>

<template>
    <p class="p-fate" role="status">
        <StatusChip v-if="line" :tone="line.tone" :icon="line.icon">{{ line.text }}</StatusChip>
    </p>
</template>
