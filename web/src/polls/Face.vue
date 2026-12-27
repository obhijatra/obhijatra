<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// A face from very unhappy (0) to very happy (1), drawn with the colour of the text around it.
const props = defineProps<{ mood: number }>();
/** How far the mouth bends: up at the ends for a smile. */
const bend = () => (props.mood - 0.5) * 9;
</script>

<template>
    <svg class="l-face" viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="12" cy="12" r="9.5" />
        <path class="l-face-eyes" d="M8.6 9.4v.9M15.4 9.4v.9" />
        <path :d="`M7.8 ${15.4 - bend() * 0.35}Q12 ${15.4 + bend()} 16.2 ${15.4 - bend() * 0.35}`" />
    </svg>
</template>

<style>
.l-face {
    inline-size: 2.25rem;
    block-size: 2.25rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
}

.l-face-eyes {
    stroke-width: 2.4;
}
</style>
