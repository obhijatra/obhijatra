<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { RecordOut } from '@/lib/api/types.gen';
import Icon from '@/ui/Icon.vue';
import { iconAttachFile, iconSync } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import type { State } from './filters';
import { d } from './words';

// The state of a record in a table, and signs for what is unusual about it.
const props = defineProps<{ record: RecordOut }>();
const signs = computed(() => [
    ...(props.record.conflict ? [{ icon: iconSync, text: d('conflict_yes') }] : []),
    ...(props.record.files_missing
        ? [{ icon: iconAttachFile, text: d('files_missing_n', { n: props.record.files_missing }) }]
        : []),
]);
</script>

<template>
    <span class="d-marks">
        <StatusChip :state="record.review as State" />
        <span v-for="s in signs" :key="s.text" class="d-sign" :title="s.text">
            <Icon size="s" :icon="s.icon" /><span class="ui-visually-hidden">{{ s.text }}</span>
        </span>
    </span>
</template>

<style>
.d-marks {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-8);
}

.d-sign {
    display: inline-flex;
    color: var(--kds-color-warning);
}
</style>
