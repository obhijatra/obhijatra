<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import { common, formatNumber } from '@/lib/i18n';
import Chip from '@/ui/Chip.vue';
import { iconFilterList } from '@/ui/icons/icons';
import { moveFocusTo } from '@/ui/use/focus';
import FilterDialog from './FilterDialog.vue';
import { type AskedAddress, type Part, partText, type State, STATES } from './filters';
import { useForm } from './form';
import { d } from './words';

// Narrows down the records of a page: by review state, and by any number of conditions.
const props = defineProps<{
    of: AskedAddress;
    /** How many records are in each state, where that is known. */
    counts?: Readonly<Record<string, number>> | undefined;
    /** Conditions that the page shows in a place of their own: 'q' for the search, or a property. */
    apart?: readonly string[] | undefined;
}>();
const form = useForm();
const adding = ref(false);

const count = (state: State | null) => {
    if (!props.counts) return '';
    const n = state ? (props.counts[state] ?? 0) : Object.values(props.counts).reduce((a, b) => a + b, 0);
    return ` · ${formatNumber(n)}`;
};
const text = (p: Part) => partText(form.shape, p, form.person);
const shown = computed(() => props.of.asked.value.parts.filter((p) => !props.apart?.includes(p.field)));
const adder = useTemplateRef<{ $el: HTMLElement }>('adder');
/** The button that took a condition away goes with it. */
const stay = () => void moveFocusTo(() => adder.value?.$el);
function remove(part: Part) {
    props.of.setParts(props.of.asked.value.parts.filter((p) => p !== part));
    stay();
}
function removeSearch() {
    props.of.search.value = '';
    stay();
}
const searched = computed(() => d('where_search', { text: props.of.asked.value.search }));
function add(part: Part) {
    adding.value = false;
    props.of.setParts([...props.of.asked.value.parts, part]);
}
</script>

<template>
    <Chip class="ui-no-print" :pressed="!of.asked.value.state" @click="of.setState(null)">
        {{ common('all') }}{{ count(null) }}
    </Chip>
    <Chip
        v-for="s in STATES"
        :key="s"
        :pressed="of.asked.value.state === s"
        @click="of.setState(of.asked.value.state === s ? null : s)"
    >
        {{ common(`state_${s}`) }}{{ count(s) }}
    </Chip>
    <Chip
        v-if="of.asked.value.search && !apart?.includes('q')"
        removable
        :remove-label="d('filter_remove', { filter: searched })"
        @remove="removeSearch"
    >
        {{ searched }}
    </Chip>
    <Chip
        v-for="p in shown"
        :key="`${p.field} ${p.op} ${p.value}`"
        removable
        :remove-label="d('filter_remove', { filter: text(p) })"
        @remove="remove(p)"
    >
        {{ text(p) }}
    </Chip>
    <Chip ref="adder" :icon="iconFilterList" aria-haspopup="dialog" @click="adding = true">{{
        d('filter_add')
    }}</Chip>
    <FilterDialog v-if="adding" @add="add" @close="adding = false" />
</template>
