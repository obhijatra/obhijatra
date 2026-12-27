<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { isPlainClick, useLinkHost } from './use/link';

// A link inside the website goes through the router; `href` is for everything else: files, other
// websites, e-mail addresses.
const props = defineProps<{ to?: string | undefined; href?: string | undefined }>();
const host = useLinkHost();
const address = computed(() => (props.to === undefined ? props.href : host.href(props.to)));

function follow(e: MouseEvent) {
    if (props.to === undefined || !isPlainClick(e)) return;
    e.preventDefault();
    host.go(props.to);
}
</script>

<template>
    <a :href="address" @click="follow"><slot /></a>
</template>
