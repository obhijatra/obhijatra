<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { AnyFormNode, OutlineItem, Question } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle, iconError, iconFlag, iconRadioButtonChecked, iconWarning } from '@/ui/icons/icons';
import type { IconShape } from '@/ui/icons/shape';
import SearchField from '@/ui/SearchField.vue';
import { useFill } from '../context';
import { forSearch, found } from '../typed';
import { nameOf } from '../tree';
import { type FillKey, t } from '../wording';

// Every question of the form with how it stands, to jump to.
const open = defineModel<boolean>('open', { required: true });
const emit = defineEmits<{ go: [node: AnyFormNode | 'end'] }>();
const fill = useFill();
const query = ref('');
const FIRST = 60;
const drawn = ref(FIRST);

const items = computed(() => fill.session.outline);
const listed = computed(() =>
    query.value === '' ? items.value : found(items.value, (i) => forSearch(nameOf(i.node)), query.value),
);

type State = Question['status'];
const LOOKS: Record<State, readonly [IconShape | null, FillKey]> = {
    answered: [iconCheckCircle, 'state_answered'],
    empty: [null, 'state_empty'],
    missing: [iconWarning, 'state_missing'],
    problem: [iconError, 'state_problem'],
};

function lookOf({ node }: OutlineItem) {
    if (node.kind !== 'question') return null;
    const state = fill.unread.has(node.id) ? 'problem' : node.status;
    const [icon, words] = LOOKS[state];
    return { state, icon, words };
}

function go(node: AnyFormNode | 'end') {
    open.value = false;
    emit('go', node);
}
/** A group on the page of its first question is not where one is; the question is. */
const isHere = ({ node }: OutlineItem) => {
    const { page } = fill.session;
    return page !== null && node === (page.kind === 'question' ? page.nodes[0] : page.node);
};
</script>

<template>
    <BottomSheet v-model:open="open" :title="t('contents')">
        <SearchField v-if="items.length > 20" v-model="query" :wait="150" :label="t('contents_search')" />
        <p v-if="!listed.length" role="status">{{ common('no_match') }}</p>
        <ul class="fill-contents">
            <li v-for="item in listed.slice(0, drawn)" :key="item.node.id">
                <button
                    type="button"
                    :class="[
                        'fill-contents-item ui-press',
                        `fill-contents-${lookOf(item)?.state ?? 'section'}`,
                        { 'fill-contents-here': isHere(item) },
                    ]"
                    :style="{ '--fill-depth': Math.min(item.depth, 4) }"
                    :aria-current="isHere(item) ? 'step' : undefined"
                    @click="go(item.node)"
                >
                    <span class="fill-contents-name" v-bind="fill.speech.value">{{ nameOf(item.node) }}</span>
                    <span v-if="lookOf(item)" class="fill-contents-state">
                        <Icon v-if="lookOf(item)?.icon" :icon="lookOf(item)!.icon!" size="s" />
                        {{ t(lookOf(item)!.words) }}
                    </span>
                    <Icon v-if="isHere(item)" :icon="iconRadioButtonChecked" size="s" :label="t('here')" />
                </button>
            </li>
        </ul>
        <Button v-if="drawn < listed.length" kind="text" @click="drawn += FIRST * 5">{{
            common('show_more')
        }}</Button>
        <template #actions>
            <Button kind="tonal" :icon="iconFlag" @click="go('end')">{{ t('to_end') }}</Button>
        </template>
    </BottomSheet>
</template>

<style>
.fill-contents-item {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 var(--kds-space-12);
    inline-size: 100%;
    min-block-size: max(var(--kds-size-target-min), 3rem);
    padding: var(--kds-space-8) var(--kds-space-12);
    padding-inline-start: calc(var(--kds-space-12) + var(--fill-depth) * var(--kds-space-16));
    border-radius: var(--kds-radius-m);
}

.fill-contents-name {
    flex: 1 1 12rem;
    min-inline-size: 0;
}

.fill-contents-section {
    font-weight: var(--kds-weight-strong);
}

.fill-contents-here {
    background: var(--kds-color-tint-selected);
}

.fill-contents-state {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.fill-contents-answered .ui-icon {
    color: var(--kds-color-success);
}

.fill-contents-missing .ui-icon {
    color: var(--kds-color-warning);
}

.fill-contents-problem .fill-contents-state {
    color: var(--kds-color-error);
}
</style>
