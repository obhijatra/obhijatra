<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// A project's colour, beside its name, so that it is found quickly in a list. It says nothing that
// the name does not say.
defineProps<{ colour: string }>();
</script>

<template><span :class="['c-mark', `c-mark-${colour}`]" aria-hidden="true" /></template>
