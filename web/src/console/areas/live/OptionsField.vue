<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref } from 'vue';
import type { LiveOption } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import Field from '@/ui/Field.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconAdd,
    iconArrowDownward,
    iconArrowUpward,
    iconCheck,
    iconClose,
    iconDelete,
    iconImage,
    iconMoreVert,
} from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import TextField from '@/ui/TextField.vue';
import { pictureUrl } from '@/polls/room';
import { listIn, newOption } from './draft';
import OptionPicture from './OptionPicture.vue';
import { h } from './words';

// The options of a question, one line for each. A list that is pasted becomes one option for each line.
const props = defineProps<{
    errors: Readonly<Record<string, string | undefined>>;
    /** Where the options stand in the poll: "content." or "content.parts.2.". */
    at: string;
    /** Options can be marked as right. */
    correct?: boolean | undefined;
    /** There are answers already: these options stay, and what is right cannot change any more. */
    fixed?: ReadonlySet<string> | undefined;
}>();
const model = defineModel<LiveOption[]>({ required: true });
const MOST = 100;
const list = ref<HTMLElement>();
const problem = computed(() => props.errors[`${props.at}options`]);

const isFixed = (o: LiveOption) => !!props.fixed?.has(o.id);
function put(at: number, change: Partial<LiveOption>) {
    model.value = model.value.map((o, i) => (i === at ? { ...o, ...change } : o));
}
const focus = (at: number) =>
    nextTick(() => list.value?.querySelectorAll<HTMLInputElement>('.h-option input[type=text]')[at]?.focus());

function add(after = model.value.length - 1) {
    if (model.value.length >= MOST) return;
    model.value = [...model.value.slice(0, after + 1), newOption(), ...model.value.slice(after + 1)];
    void focus(after + 1);
}

function paste(e: ClipboardEvent, at: number) {
    const lines = listIn(e.clipboardData?.getData('text') ?? '');
    if (lines.length < 2) return;
    e.preventDefault();
    const empty = !model.value[at]!.text.trim();
    const made = lines.map((text) => ({ ...newOption(), text }));
    if (empty) made[0] = { ...model.value[at]!, text: lines[0]! };
    const rest = model.value.slice(at + 1);
    // Empty lines that a new poll begins with are filled first.
    while (rest.length && !rest[0]!.text && !rest[0]!.picture && !isFixed(rest[0]!)) rest.shift();
    model.value = [...model.value.slice(0, empty ? at : at + 1), ...made, ...rest].slice(0, MOST);
    void focus(Math.min(at + made.length - (empty ? 1 : 0), model.value.length - 1));
}

/** By the ID of the option: lines come and go, and change places. */
const pictures = new Map<string, InstanceType<typeof OptionPicture>>();
const keep = (id: string, el: unknown) =>
    el ? pictures.set(id, el as InstanceType<typeof OptionPicture>) : pictures.delete(id);
const lines = (o: LiveOption, at: number): MenuItem[] => [
    o.picture
        ? { id: 'plain', label: h('picture_remove'), icon: iconDelete }
        : { id: 'picture', label: h('picture_add'), icon: iconImage },
    { id: 'up', label: h('move_up'), icon: iconArrowUpward, disabled: at === 0 },
    { id: 'down', label: h('move_down'), icon: iconArrowDownward, disabled: at === model.value.length - 1 },
    {
        id: 'remove',
        label: h('option_remove_this'),
        icon: iconClose,
        danger: true,
        divider: true,
        disabled: stays(o),
    },
];
const stays = (o: LiveOption) => isFixed(o) || model.value.length <= 2;
const remove = (o: LiveOption) => (model.value = model.value.filter((x) => x.id !== o.id));
function choose(what: string, at: number) {
    const all = [...model.value];
    if (what === 'remove') return void remove(all[at]!);
    if (what === 'plain') put(at, { picture: '' });
    else if (what === 'picture') pictures.get(all[at]!.id)?.choose();
    else {
        const to = what === 'up' ? at - 1 : at + 1;
        [all[at], all[to]] = [all[to]!, all[at]!];
        model.value = all;
    }
}
</script>

<template>
    <Field
        :label="h('options')"
        group="group"
        :hint="correct ? h('options_hint_correct') : h('options_hint')"
        :error="problem"
    >
        <ol ref="list" class="h-options">
            <li v-for="(o, i) in model" :key="o.id" class="h-option">
                <IconButton
                    v-if="correct"
                    :icon="iconCheck"
                    :kind="o.correct ? 'filled' : 'outlined'"
                    :pressed="!!o.correct"
                    :disabled="!!fixed"
                    :label="h('option_correct', { n: i + 1 })"
                    @click="put(i, { correct: !o.correct })"
                />
                <img v-if="o.picture" class="h-option-picture" :src="pictureUrl(o.picture)" alt="" />
                <TextField
                    hide-label
                    autocomplete="off"
                    :label="h('option_n', { n: i + 1 })"
                    :placeholder="h('option_n', { n: i + 1 })"
                    :model-value="o.text"
                    :error="errors[`${at}options.${i}.text`]"
                    @update:model-value="put(i, { text: $event })"
                    @keydown.enter.prevent="add(i)"
                    @paste="paste($event, i)"
                />
                <Menu :items="lines(o, i)" placement="below-end" @choose="choose($event, i)">
                    <template #trigger="{ props: trigger }"
                        ><IconButton
                            v-bind="trigger"
                            :icon="iconMoreVert"
                            :label="h('option_more', { n: i + 1 })"
                    /></template>
                </Menu>
                <IconButton
                    class="h-option-remove"
                    :icon="iconClose"
                    :label="h('option_remove', { n: i + 1 })"
                    :disabled="stays(o)"
                    @click="remove(o)"
                />
                <OptionPicture
                    :ref="(el) => void keep(o.id, el)"
                    :label="h('picture_for', { n: i + 1 })"
                    @done="put(i, { picture: $event })"
                />
            </li>
        </ol>
        <Button :icon="iconAdd" :disabled="model.length >= MOST" @click="add()">{{ h('option_add') }}</Button>
    </Field>
</template>

<style>
.h-options {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    margin-block-end: var(--kds-space-12);
}

.h-option {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 0;
}

.h-option > .ui-field {
    flex: 1 1 9rem;
    margin-inline: var(--kds-space-4);
}

/* On a phone the menu of the line has it, so that there is room to write. */
@media (max-width: 40em) {
    .h-option-remove {
        display: none;
    }
}

.h-option-picture {
    inline-size: 44px;
    block-size: 44px;
    margin-inline-start: var(--kds-space-4);
    border-radius: var(--kds-radius-s);
    object-fit: cover;
}
</style>
