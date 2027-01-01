<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { AnyFormNode, Question } from '@/engine/types';
import { useFill } from '../context';
import { childrenOf, entryName, entryTitle, elementOf, workedOut } from '../tree';
import { t } from '../wording';
import AnswerView from './AnswerView.vue';
import { FormText } from './FormText';

defineOptions({ name: 'RecordNodes' });

// Questions and answers of a record, with a heading for each group and entry.
const props = defineProps<{ nodes: readonly AnyFormNode[]; all: boolean; level: number }>();
defineSlots<{ beside?(props: { question: Question }): unknown }>();
const fill = useFill();
/** Whether there is something to read in it. A note without a value has only words for the person asking. */
function says(node: AnyFormNode): boolean {
    if (!node.relevant) return false;
    if (node.kind === 'note') return Boolean(node.value);
    if (node.kind === 'question') return props.all || node.answered;
    return childrenOf(node).some(says);
}
const shown = computed(() => props.nodes.filter(says));
const headingOf = (node: AnyFormNode) =>
    node.kind === 'instance'
        ? entryTitle(node)
        : node.label?.plain
          ? node.label
          : node.kind === 'repeat'
            ? entryName(node)
            : null;
const tag = computed(() => `h${Math.min(props.level, 6)}`);
</script>

<template>
    <div class="fill-record-nodes">
        <template v-for="node in shown" :key="node.id">
            <div
                v-if="node.kind === 'question' || node.kind === 'note'"
                :id="elementOf(node)"
                class="fill-record-line"
            >
                <div class="fill-record-question">
                    <p class="ui-muted fill-title" v-bind="fill.speech.value" :dir="fill.dirOf(node)">
                        <FormText :text="node.label?.plain ? node.label : t('no_label')" />
                    </p>
                    <AnswerView v-if="node.kind === 'question'" :question="node" />
                    <p v-else class="fill-answer" dir="auto">{{ workedOut(node.value ?? '') }}</p>
                </div>
                <div v-if="node.kind === 'question' && $slots.beside" class="fill-record-beside">
                    <slot name="beside" :question="node" />
                </div>
            </div>
            <section
                v-else
                :class="['fill-record-group', { 'fill-entry': node.kind === 'instance' }]"
                :aria-labelledby="headingOf(node) ? `${elementOf(node)}-label` : undefined"
            >
                <component
                    :is="tag"
                    v-if="headingOf(node)"
                    :id="`${elementOf(node)}-label`"
                    :class="['fill-title', level < 4 ? 'ui-title-s' : 'ui-label']"
                    v-bind="fill.speech.value"
                    :dir="fill.dirOf(node)"
                >
                    <FormText :text="headingOf(node)" />
                </component>
                <RecordNodes
                    :nodes="childrenOf(node)"
                    :all="all"
                    :level="headingOf(node) ? level + 1 : level"
                >
                    <template v-if="$slots.beside" #beside="slot"
                        ><slot name="beside" v-bind="slot"
                    /></template>
                </RecordNodes>
            </section>
        </template>
    </div>
</template>

<style>
.fill-record-nodes,
.fill-record-group {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-16);
}

/* A long record is laid out only where it is looked at. */
.fill-record-nodes > * {
    content-visibility: auto;
    contain-intrinsic-block-size: auto 4rem;
}

.fill-record-line {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8) var(--kds-space-16);
}

.fill-record-question {
    display: grid;
    flex: 1 1 16rem;
    gap: 2px;
    min-inline-size: 0;
}

@media print {
    .fill-record-nodes > * {
        content-visibility: visible;
        break-inside: avoid;
    }
}
</style>
