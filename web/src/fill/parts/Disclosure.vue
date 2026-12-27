<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useId } from 'vue';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore } from '@/ui/icons/icons';

// Something that stays out of the way until it is asked for.
defineProps<{ label: string }>();
const open = defineModel<boolean>('open', { default: false });
const id = useId();
const seen = ref(open.value);
const toggle = () => {
    open.value = !open.value;
    seen.value = true;
};
</script>

<template>
    <div class="fill-disclosure">
        <button
            type="button"
            class="fill-disclosure-button ui-press"
            :aria-expanded="open"
            :aria-controls="id"
            @click="toggle"
        >
            <Icon :icon="iconExpandMore" size="s" />
            {{ label }}
        </button>
        <div v-show="open" :id="id"><slot v-if="seen || open" /></div>
    </div>
</template>

<style>
.fill-disclosure-button {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-4);
    min-block-size: max(var(--kds-size-target-min), var(--ui-control));
    padding-inline: 0 var(--kds-space-12);
    border-radius: var(--kds-radius-s);
    color: var(--kds-color-primary);
    font-weight: var(--kds-weight-strong);
}

.fill-disclosure-button > .ui-icon {
    transition: transform var(--kds-motion-spatial-fast) var(--kds-ease-standard);
}

.fill-disclosure-button[aria-expanded='true'] > .ui-icon {
    transform: rotate(180deg);
}
</style>
