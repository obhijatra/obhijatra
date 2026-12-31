<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, ref, watch } from 'vue';
import type { LivePart } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconAdd,
    iconArrowDownward,
    iconArrowUpward,
    iconContentCopy,
    iconDelete,
    iconError,
    iconExpandMore,
    iconMoreVert,
} from '@/ui/icons/icons';
import Icon from '@/ui/Icon.vue';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { randomId } from '@/lib/uuid';
import { kindIcon, kindName } from '@/polls/kinds';
import { PART_KINDS } from '@/polls/room';
import ContentFields from './ContentFields.vue';
import { newContent, newPart } from './draft';
import OptionsField from './OptionsField.vue';
import PictureField from './PictureField.vue';
import { failed, sending } from './picture';
import { h } from './words';

// The questions of a quiz or a survey. One is open at a time, so that a long quiz stays in sight.
const props = defineProps<{
    of: 'quiz' | 'survey';
    errors: Readonly<Record<string, string | undefined>>;
    fixed?: ReadonlySet<string> | undefined;
}>();
const model = defineModel<LivePart[]>({ required: true });
const most = props.of === 'quiz' ? 100 : 50;
const open = ref(model.value.length === 1 ? model.value[0]!.id : '');
const list = ref<HTMLElement>();

const isFixed = (p: LivePart) => !!props.fixed?.has(p.id);
const put = (id: string, change: Partial<LivePart>) =>
    (model.value = model.value.map((p) => (p.id === id ? { ...p, ...change } : p)));
const wrong = (at: number) =>
    Object.entries(props.errors).some(([k, v]) => v && k.startsWith(`content.parts.${at}.`));

/**
 * Questions that were closed while a picture was on its way. They stay on the page, out of sight, until it has arrived:
 * otherwise nothing would be there to take it in.
 */
const waiting = ref<readonly string[]>([]);
watch(
    open,
    (_, was) => {
        if (was && sending.value) waiting.value = [...waiting.value, was];
    },
    { flush: 'sync' },
);
watch(sending, (n) => {
    if (n) return;
    // One that did not arrive is said where it was chosen.
    const at = waiting.value.length ? failed.value?.closest<HTMLElement>('[data-part]') : undefined;
    if (at && list.value?.contains(at)) open.value = at.dataset['part']!;
    waiting.value = [];
});

async function show(id: string) {
    open.value = id;
    await nextTick();
    list.value?.querySelector<HTMLInputElement>('.h-part-open input[type=text]')?.focus();
}
async function add(kind: string) {
    const part = newPart(kind);
    model.value = [...model.value, part];
    await show(part.id);
}
/** Another kind keeps the words of the question. */
function turn(p: LivePart, kind: string) {
    const { id, title, picture, needed, options } = p;
    const fresh = newContent(kind);
    const kept = fresh.options && options?.some((o) => o.text) ? { options } : {};
    model.value = model.value.map((x) =>
        x.id === id
            ? { id, title, kind, ...(picture && { picture }), ...(needed && { needed }), ...fresh, ...kept }
            : x,
    );
}

const lines = (p: LivePart, at: number): MenuItem[] => [
    {
        id: 'up',
        label: h('move_up'),
        icon: iconArrowUpward,
        disabled: at === 0 || (props.of === 'quiz' && !!props.fixed?.size),
    },
    {
        id: 'down',
        label: h('move_down'),
        icon: iconArrowDownward,
        disabled: at === model.value.length - 1 || (props.of === 'quiz' && !!props.fixed?.size),
    },
    { id: 'copy', label: h('part_copy'), icon: iconContentCopy, disabled: model.value.length >= most },
    {
        id: 'remove',
        label: h('part_remove'),
        icon: iconDelete,
        danger: true,
        divider: true,
        disabled: isFixed(p),
    },
];
async function choose(what: string, at: number) {
    const all = [...model.value];
    const p = all[at]!;
    if (what === 'remove') all.splice(at, 1);
    else if (what === 'copy') {
        const copy = JSON.parse(JSON.stringify(p)) as LivePart;
        copy.id = randomId();
        for (const o of copy.options ?? []) o.id = randomId();
        all.splice(at + 1, 0, copy);
        model.value = all;
        return show(copy.id);
    } else {
        const to = what === 'up' ? at - 1 : at + 1;
        [all[at], all[to]] = [all[to]!, all[at]!];
    }
    model.value = all;
}

// The first question that is not right opens, so that the keyboard can go there.
watch(
    () => props.errors,
    () => {
        const at = model.value.findIndex((_, i) => wrong(i));
        if (at >= 0) open.value = model.value[at]!.id;
    },
    { flush: 'sync' },
);
</script>

<template>
    <div class="ui-stack">
        <ol ref="list" class="h-parts">
            <li
                v-for="(p, i) in model"
                :key="p.id"
                :class="['h-part', { 'h-part-open': open === p.id }]"
                :data-part="p.id"
            >
                <div class="h-part-head">
                    <button
                        type="button"
                        class="h-part-name ui-press"
                        :aria-expanded="open === p.id"
                        @click="open === p.id ? (open = '') : show(p.id)"
                    >
                        <Icon v-if="wrong(i)" :icon="iconError" class="h-part-wrong" />
                        <Icon v-else-if="of === 'survey'" :icon="kindIcon(p.kind ?? '')" />
                        <span class="h-part-title"
                            ><span class="ui-num">{{ formatNumber(i + 1) }}.</span>
                            {{ p.title || h('part_untitled') }}</span
                        >
                        <Icon :icon="iconExpandMore" :class="{ 'h-part-turned': open === p.id }" />
                    </button>
                    <Menu :items="lines(p, i)" placement="below-end" @choose="choose($event, i)">
                        <template #trigger="{ props: trigger }"
                            ><IconButton
                                v-bind="trigger"
                                :icon="iconMoreVert"
                                :label="h('part_more', { n: i + 1 })"
                        /></template>
                    </Menu>
                </div>
                <div
                    v-if="open === p.id || waiting.includes(p.id)"
                    v-show="open === p.id"
                    class="ui-stack h-part-body"
                >
                    <TextField
                        autocomplete="off"
                        :label="h('question')"
                        :model-value="p.title"
                        :error="errors[`content.parts.${i}.title`]"
                        @update:model-value="put(p.id, { title: $event })"
                    />
                    <Select
                        v-if="of === 'survey'"
                        width="m"
                        :label="h('answer_as')"
                        :disabled="isFixed(p)"
                        :options="PART_KINDS.map((k) => ({ value: k as string, label: kindName(k) }))"
                        :model-value="p.kind ?? 'choice'"
                        @update:model-value="turn(p, $event ?? 'choice')"
                    />
                    <template v-if="of === 'quiz'">
                        <OptionsField
                            correct
                            :errors="errors"
                            :at="`content.parts.${i}.`"
                            :fixed="isFixed(p) ? fixed : undefined"
                            :model-value="p.options ?? []"
                            @update:model-value="put(p.id, { options: $event })"
                        />
                        <Select
                            width="m"
                            :label="h('seconds')"
                            :options="
                                [...new Set([10, 15, 20, 30, 45, 60, 90, 120, 300, p.seconds ?? 20])]
                                    .sort((a, b) => a - b)
                                    .map((n) => ({ value: n, label: h('seconds_n', { n }) }))
                            "
                            :model-value="p.seconds ?? 20"
                            @update:model-value="put(p.id, { seconds: $event ?? 20 })"
                        />
                    </template>
                    <template v-else>
                        <ContentFields
                            in-survey
                            :kind="p.kind ?? 'choice'"
                            :errors="errors"
                            :at="`content.parts.${i}.`"
                            :fixed="isFixed(p) ? fixed : undefined"
                            :answered="isFixed(p)"
                            :model-value="p"
                            @update:model-value="put(p.id, $event)"
                        />
                        <Checkbox
                            :label="h('needed')"
                            :model-value="!!p.needed"
                            @update:model-value="put(p.id, { needed: $event })"
                        />
                    </template>
                    <PictureField
                        :model-value="p.picture ?? ''"
                        @update:model-value="put(p.id, { picture: $event })"
                    />
                </div>
            </li>
        </ol>
        <p v-if="errors['content.parts']" class="c-error" role="alert">{{ errors['content.parts'] }}</p>
        <div>
            <Button
                v-if="of === 'quiz'"
                :icon="iconAdd"
                :disabled="model.length >= most"
                @click="add('quiz')"
                >{{ h('part_add') }}</Button
            >
            <Menu
                v-else
                :items="PART_KINDS.map((k) => ({ id: k, label: kindName(k), icon: kindIcon(k) }))"
                :label="h('part_add')"
                @choose="add"
            >
                <template #trigger="{ props: trigger }"
                    ><Button
                        :icon="iconAdd"
                        :trailing="iconExpandMore"
                        :disabled="model.length >= most"
                        v-bind="trigger"
                        >{{ h('part_add') }}</Button
                    ></template
                >
            </Menu>
        </div>
    </div>
</template>

<style>
.h-parts {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
}

.h-part {
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
}

.h-part-head {
    display: flex;
    align-items: center;
    padding-inline-end: var(--kds-space-4);
}

.h-part-name {
    display: flex;
    flex: 1;
    align-items: center;
    gap: var(--kds-space-12);
    min-inline-size: 0;
    min-block-size: 3rem;
    padding: var(--kds-space-8) var(--kds-space-16);
    border-radius: var(--kds-radius-m);
}

.h-part-title {
    flex: 1;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.h-part-open .h-part-title {
    font-weight: var(--kds-weight-strong);
}

.h-part-turned {
    transform: rotate(180deg);
}

.h-part-wrong {
    color: var(--kds-color-error);
}

.h-part-body {
    padding: var(--kds-space-8) var(--kds-space-16) var(--kds-space-16);
}
</style>
