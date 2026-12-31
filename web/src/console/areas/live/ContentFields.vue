<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveContent } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n';
import Checkbox from '@/ui/Checkbox.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import OptionsField from './OptionsField.vue';
import OrderField from './OrderField.vue';
import TopicsField from './TopicsField.vue';
import { h } from './words';

// The fields of one kind of poll, also as one question of a survey.
const props = defineProps<{
    kind: string;
    errors: Readonly<Record<string, string | undefined>>;
    /** "content." or "content.parts.2." */
    at: string;
    inSurvey?: boolean | undefined;
    fixed?: ReadonlySet<string> | undefined;
    /** Somebody has answered already. */
    answered?: boolean | undefined;
    /** People can give a name in this session. */
    names?: boolean | undefined;
    /** It was started before. What stands on the screen is then chosen on the page where it is led. */
    begun?: boolean | undefined;
}>();
const model = defineModel<LiveContent>({ required: true });
const put = (change: Partial<LiveContent>) => (model.value = { ...model.value, ...change });

const numbers = (from: number, to: number) =>
    Array.from({ length: to - from + 1 }, (_, i) => ({ value: from + i, label: formatNumber(from + i) }));
/** Lengths to choose from, and the one that is set, whatever it is. */
const lengths = (all: number[], now: number) =>
    [...new Set([...all, now])]
        .sort((a, b) => a - b)
        .map((n) => ({ value: n, label: h('letters_n', { n }) }));

const options = computed({ get: () => model.value.options ?? [], set: (o) => follow({ options: o }) });
const all = computed(() => options.value.length + (model.value.other ? 1 : 0));
const many = computed(() => (model.value.max ?? 1) > 1);

/** Who could choose everything still can when there is more to choose from. */
function follow(change: Partial<LiveContent>) {
    const everything = many.value && model.value.max === all.value;
    const next = { ...model.value, ...change };
    if (everything) next.max = Math.max(2, (next.options?.length ?? 0) + (next.other ? 1 : 0));
    model.value = next;
}

function several(on: boolean) {
    put(on ? { min: 1, max: Math.max(2, all.value) } : { min: 1, max: 1 });
}
function most(max: number) {
    put({ max, min: Math.min(model.value.min ?? 1, max) });
}
function look(l: string) {
    put({ look: l, ...(l === 'faces' && (model.value.steps ?? 5) > 5 && { steps: 5 }) });
}
const check = (
    name: 'shuffle' | 'reactions' | 'show_names' | 'moderated' | 'down' | 'own_labels' | 'similar',
) => ({
    modelValue: !!model.value[name],
    'onUpdate:modelValue': (on: boolean) => put({ [name]: on }),
});
</script>

<template>
    <template v-if="kind === 'choice'">
        <OptionsField v-model="options" :errors="errors" :at="at" :correct="!inSurvey" :fixed="fixed" />
        <div class="h-ticks">
            <Checkbox :label="h('several')" :model-value="many" @update:model-value="several" />
            <div v-if="many" class="h-row">
                <Select
                    width="s"
                    :label="h('at_least')"
                    :error="errors[`${at}min`]"
                    :options="numbers(1, Math.min(model.max ?? 1, Math.max(all, 1)))"
                    :model-value="model.min ?? 1"
                    @update:model-value="put({ min: $event ?? 1 })"
                />
                <Select
                    width="s"
                    :label="h('at_most')"
                    :error="errors[`${at}max`]"
                    :options="numbers(1, Math.max(all, 1))"
                    :model-value="Math.min(model.max ?? 1, Math.max(all, 1))"
                    @update:model-value="most($event ?? 1)"
                />
            </div>
            <Checkbox
                :label="h('other')"
                :hint="h('other_hint')"
                :model-value="!!model.other"
                @update:model-value="follow({ other: $event })"
            />
            <Checkbox v-bind="check('shuffle')" :label="h('shuffle')" />
            <Checkbox
                :label="h('order_votes')"
                :model-value="model.order === 'votes'"
                @update:model-value="put({ order: $event ? 'votes' : 'given' })"
            />
            <Checkbox
                :label="h('figures_count')"
                :model-value="model.figures === 'count'"
                @update:model-value="put({ figures: $event ? 'count' : 'percent' })"
            />
        </div>
    </template>
    <template v-else-if="kind === 'ranking'">
        <OptionsField v-model="options" :errors="errors" :at="at" :fixed="fixed" />
        <Select
            width="m"
            :label="h('rank')"
            :options="[{ value: 0, label: h('rank_all') }, ...numbers(1, Math.max(1, options.length - 1))]"
            :model-value="(model.rank ?? 0) >= options.length ? 0 : (model.rank ?? 0)"
            @update:model-value="put({ rank: $event ?? 0 })"
        />
        <Checkbox v-bind="check('shuffle')" :label="h('shuffle')" />
    </template>
    <template v-else-if="kind === 'words'">
        <div class="h-row">
            <Select
                width="s"
                :label="h('entries')"
                :options="numbers(1, 10)"
                :model-value="model.entries ?? 3"
                @update:model-value="put({ entries: $event ?? 3 })"
            />
            <Select
                width="m"
                :label="h('word_length')"
                :options="lengths([15, 25, 50], model.length ?? 25)"
                :model-value="model.length ?? 25"
                @update:model-value="put({ length: $event ?? 25 })"
            />
        </div>
        <Checkbox v-bind="check('similar')" :label="h('similar')" :hint="h('similar_hint')" />
    </template>
    <template v-else-if="kind === 'rating'">
        <RadioGroup
            :label="h('look')"
            :options="
                (['stars', 'faces', 'numbers'] as const).map((l) => ({ value: l, label: h(`look_${l}`) }))
            "
            :model-value="(model.look ?? 'stars') as 'stars'"
            @update:model-value="look($event ?? 'stars')"
        />
        <Select
            width="s"
            :label="h('steps')"
            :disabled="answered"
            :hint="answered ? h('steps_fixed') : undefined"
            :options="numbers(2, model.look === 'faces' ? 5 : 10)"
            :model-value="model.steps ?? 5"
            @update:model-value="put({ steps: $event ?? 5 })"
        />
        <TextField
            optional
            maxlength="60"
            :label="h('low')"
            :hint="h('low_hint')"
            :model-value="model.low ?? ''"
            @update:model-value="put({ low: $event })"
        />
        <TextField
            optional
            maxlength="60"
            :label="h('high')"
            :model-value="model.high ?? ''"
            @update:model-value="put({ high: $event })"
        />
    </template>
    <template v-else-if="['text', 'ideas', 'questions'].includes(kind)">
        <div class="h-row">
            <Select
                v-if="kind !== 'questions' && !inSurvey"
                width="s"
                :label="h('entries')"
                :options="numbers(1, kind === 'ideas' ? 50 : 20)"
                :model-value="model.entries ?? (kind === 'ideas' ? 10 : 1)"
                @update:model-value="put({ entries: $event ?? 1 })"
            />
            <Select
                width="m"
                :label="h('length')"
                :options="
                    lengths(kind === 'text' ? [100, 300, 1000, 2000] : [100, 300, 1000], model.length ?? 300)
                "
                :model-value="model.length ?? 300"
                @update:model-value="put({ length: $event ?? 300 })"
            />
        </div>
        <div v-if="kind !== 'questions' && !inSurvey" class="h-ticks">
            <Checkbox
                v-bind="check('moderated')"
                :label="h('moderated_text')"
                :hint="h('moderated_text_hint')"
            />
            <Checkbox v-bind="check('reactions')" :label="h('reactions')" />
            <Checkbox v-if="names" v-bind="check('show_names')" :label="h('show_names')" />
        </div>
        <OrderField
            v-if="!inSurvey && !begun"
            :kind="kind"
            :content="model"
            @choose="put({ sort: $event })"
        />
        <TopicsField
            v-if="kind === 'ideas'"
            :label="h('groups')"
            :hint="h('groups_hint')"
            :add="h('group_add')"
            :errors="errors"
            :at="`${at}groups.`"
            :model-value="model.groups ?? []"
            @update:model-value="put({ groups: $event })"
        />
        <template v-if="kind === 'questions'">
            <div class="h-ticks">
                <Checkbox v-bind="check('moderated')" :label="h('moderated')" :hint="h('moderated_hint')" />
                <Checkbox v-bind="check('down')" :label="h('down')" />
            </div>
            <Select
                width="m"
                :label="h('replies')"
                :options="
                    (['hosts', 'all', 'off'] as const).map((r) => ({ value: r, label: h(`replies_${r}`) }))
                "
                :model-value="(model.replies ?? 'hosts') as 'hosts'"
                @update:model-value="put({ replies: $event ?? 'hosts' })"
            />
            <TopicsField
                :label="h('labels')"
                :hint="h('labels_hint')"
                :add="h('label_add')"
                :errors="errors"
                :at="`${at}labels.`"
                :model-value="model.labels ?? []"
                @update:model-value="put({ labels: $event })"
            />
            <Checkbox v-if="model.labels?.length" v-bind="check('own_labels')" :label="h('own_labels')" />
        </template>
    </template>
</template>

<style>
.h-ticks {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
}

.h-row {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--kds-space-16);
}

/* With letters twice the size, 11rem is wider than a phone. */
.h-row > * {
    min-inline-size: min(11rem, 100%);
}
</style>
