<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { qrShape } from './qr';

// Always black on white, in every theme: many phone cameras do not read anything else. Nothing is shown for a text
// that is too long for a code; where that can happen, the page asks qrShape() and says so.
const props = defineProps<{
    text: string;
    /** What scanning it does: "QR code that connects a phone to this server". */
    label: string;
    /** The side in px on screen; printed it is as large as its box allows. */
    size?: number | undefined;
}>();

const code = computed(() => qrShape(props.text));
</script>

<template>
    <svg
        v-if="code"
        class="ui-qr"
        role="img"
        :aria-label="label"
        :viewBox="`0 0 ${code.side} ${code.side}`"
        :style="{ inlineSize: `${size ?? 200}px` }"
        shape-rendering="crispEdges"
    >
        <path :d="code.path" />
    </svg>
</template>

<style>
.ui-qr {
    display: block;
    block-size: auto;
    border-radius: var(--kds-radius-s);
    background: var(--kds-color-qr-light);
    fill: var(--kds-color-qr-dark);
    forced-color-adjust: none;
    print-color-adjust: exact;
}
</style>
