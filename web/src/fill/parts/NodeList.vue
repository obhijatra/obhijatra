<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { AnyFormNode } from '@/engine/types';
import { lazily } from '@/lib/lazily';
import { useFill } from '../context';
import { blocksOf, elementOf } from '../tree';
import { FormText } from './FormText';
import MediaBlock from './MediaBlock.vue';
import QuestionBox from './QuestionBox.vue';
import TableOfChoices from './TableOfChoices.vue';

defineOptions({ name: 'NodeList' });

const RepeatInline = lazily(() => import('./RepeatInline.vue'));

// Questions that share a screen, with the groups and entries among them.
const props = defineProps<{ nodes: readonly AnyFormNode[]; level?: number | undefined }>();
const fill = useFill();
const blocks = computed(() => blocksOf(props.nodes));
/** Widths (w1 to w12) lay questions side by side on wide screens. */
const grid = computed(
    () => fill.form.style.grid || props.nodes.some((node) => node.appearance.width !== null),
);
const span = (node: AnyFormNode) =>
    node.appearance.width === null ? undefined : { '--fill-span': node.appearance.width };
const depth = computed(() => Math.min(props.level ?? 3, 6));
</script>

<template>
    <div :class="['fill-nodes', { 'fill-nodes-grid': grid }]">
        <template
            v-for="block in blocks"
            :key="block.kind === 'node' ? block.node.id : (block.head ?? block.rows[0])?.id"
        >
            <TableOfChoices v-if="block.kind === 'table'" :head="block.head" :rows="block.rows" />
            <QuestionBox
                v-else-if="block.node.kind === 'question' || block.node.kind === 'note'"
                :node="block.node"
                :style="span(block.node)"
            />
            <RepeatInline v-else-if="block.node.kind === 'repeat'" :repeat="block.node" :level="depth" />
            <section
                v-else
                class="fill-group"
                :aria-labelledby="block.node.label?.plain ? `${elementOf(block.node)}-label` : undefined"
                :style="span(block.node)"
            >
                <component
                    :is="`h${depth}`"
                    v-if="block.node.label?.plain"
                    :id="`${elementOf(block.node)}-label`"
                    class="ui-title-s fill-title"
                    v-bind="fill.speech.value"
                    :dir="fill.dirOf(block.node)"
                >
                    <FormText :text="block.node.label" />
                </component>
                <MediaBlock
                    v-if="block.node.kind === 'group'"
                    :media="block.node.media"
                    :about="block.node.label?.plain ?? ''"
                />
                <NodeList :nodes="block.node.children" :level="depth + 1" />
            </section>
        </template>
    </div>
</template>

<style>
.fill-nodes {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-32) var(--kds-space-16);
}

.fill-group {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--kds-space-16);
}

@media (min-width: 37.5em) {
    .fill-nodes-grid {
        grid-template-columns: repeat(12, minmax(0, 1fr));
    }

    .fill-nodes-grid > * {
        grid-column: span var(--fill-span, 12);
    }
}
</style>
