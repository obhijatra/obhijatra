<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { w } from '@/polls/words';

// What the server keeps about a participant, said before anybody answers.
const props = defineProps<{ names: string; days: number; name?: string | undefined }>();
const who = computed(() =>
    props.names === 'off' || (props.names === 'optional' && !props.name)
        ? w('kept_nameless')
        : props.names === 'needed' || props.name
          ? w('kept_named')
          : w('kept_maybe'),
);
</script>

<template>
    <div class="p-kept ui-stack-s">
        <p>{{ who }}</p>
        <p>{{ w('kept_times') }}</p>
        <p>{{ w('kept_long', { n: days }) }}</p>
        <p>{{ w('kept_not') }}</p>
    </div>
</template>
