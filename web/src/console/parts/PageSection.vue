<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useId } from 'vue';

// One subject on a long page, such as the settings: its name and what it is about, and beside them
// the controls. The default slot takes the controls.
defineProps<{ heading: string; text?: string | undefined }>();
const id = useId();
</script>

<template>
    <section class="c-section" :aria-labelledby="id">
        <div class="c-section-head">
            <h2 :id="id" class="ui-title-s">{{ heading }}</h2>
            <p v-if="text || $slots.text">
                <slot name="text">{{ text }}</slot>
            </p>
        </div>
        <div class="ui-stack"><slot /></div>
    </section>
</template>
