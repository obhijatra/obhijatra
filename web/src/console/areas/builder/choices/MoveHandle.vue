<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconArrowDownward,
    iconArrowUpward,
    iconDragIndicator,
    iconFirstPage,
    iconLastPage,
} from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import { c } from '../words';
import type { Step } from './rows';

// Drags a row to another place. Pressed without dragging it opens a menu that does the same in words.
const props = defineProps<{ name: string; index: number; total: number }>();
defineEmits<{ move: [step: Step]; grab: [e: PointerEvent] }>();
const steps = computed((): MenuItem[] => {
    const [top, end] = [props.index === 0, props.index === props.total - 1];
    return [
        { id: 'up', label: c('move_up'), icon: iconArrowUpward, disabled: top },
        { id: 'down', label: c('move_down'), icon: iconArrowDownward, disabled: end },
        { id: 'first', label: c('move_first'), icon: iconFirstPage, disabled: top },
        { id: 'last', label: c('move_last'), icon: iconLastPage, disabled: end },
    ];
});
</script>

<template>
    <Menu :items="steps" placement="below-start" @choose="$emit('move', $event as Step)">
        <template #trigger="{ props: button }">
            <IconButton
                v-bind="button"
                small
                class="choice-handle"
                :icon="iconDragIndicator"
                :label="c('move', { name })"
                @pointerdown="$emit('grab', $event)"
            />
        </template>
    </Menu>
</template>

<style>
.choice-handle {
    cursor: grab;
    touch-action: none;
}
</style>
