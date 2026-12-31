<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue';
import { router } from '../router';
import { sync } from '../state/app';
import { standing } from '../state/progress';

// Tells people who cannot see the line at the top how sending goes: only when it changes, at most
// every ten seconds, and never while they fill in a form.
const every = 10_000;
const said = ref('');
const filling = computed(() => router.currentRoute.value.path.startsWith('/fill/'));
const line = computed(() => (sync.value ? standing(sync.value).text : ''));
let timer: ReturnType<typeof setTimeout> | undefined;
let last = 0;

watch([line, filling], () => {
    clearTimeout(timer);
    if (filling.value) return;
    timer = setTimeout(
        () => {
            last = Date.now();
            said.value = line.value;
        },
        Math.max(1000, last + every - Date.now()),
    );
});
onScopeDispose(() => clearTimeout(timer));
</script>

<template>
    <p class="ui-visually-hidden" role="status">{{ said }}</p>
</template>
