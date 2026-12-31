<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import type { LiveOption } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n/format';
import Field from '@/ui/Field.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconArrowUpward, iconClose } from '@/ui/icons/icons';
import { pictureUrl, shuffled, type Asked, type Value } from '../room';
import { theirs, w } from '../words';

// Putting options in order: pressing one gives it the next place. That needs no dragging, so it works with
// a thumb, a keyboard and a screen reader alike.
const props = defineProps<{
    asked: Asked;
    label: string;
    labelLang?: string | undefined;
    hideLabel?: boolean | undefined;
    error?: string | undefined;
    required?: boolean | undefined;
    seed?: string | undefined;
}>();
const model = defineModel<Value>({ required: true });
const box = useTemplateRef<HTMLElement>('box');
const c = computed(() => props.asked.content);
const options = computed<readonly LiveOption[]>(() => {
    const all = c.value.options ?? [];
    return c.value.shuffle && props.seed ? shuffled(all, `${props.seed} ${props.asked.id}`) : all;
});
const order = computed(() =>
    (model.value.order ?? []).flatMap((id) => options.value.find((o) => o.id === id) ?? []),
);
const rest = computed(() => options.value.filter((o) => !order.value.includes(o)));
const most = computed(() => c.value.rank ?? options.value.length);
const full = computed(() => order.value.length >= most.value);
const said = ref('');
const nameOf = (o: LiveOption) => o.text || w('picture_n', { n: (c.value.options ?? []).indexOf(o) + 1 });

function put(ids: LiveOption[]) {
    model.value = { order: ids.map((o) => o.id) };
}

async function focusOn(part: string, at: number) {
    await nextTick();
    const all = [...(box.value?.querySelectorAll<HTMLButtonElement>(part) ?? [])];
    (all[Math.min(at, all.length - 1)] ?? box.value?.querySelector('button'))?.focus();
}

function add(o: LiveOption, at: number) {
    put([...order.value, o]);
    said.value = w('ranked', { name: nameOf(o), n: order.value.length });
    void focusOn('.l-rank-add', at);
}

function remove(o: LiveOption, at: number) {
    put(order.value.filter((x) => x !== o));
    said.value = w('unranked', { name: nameOf(o) });
    void focusOn('.l-rank-remove button', at);
}

function up(at: number) {
    const ids = [...order.value];
    const [o] = ids.splice(at, 1);
    ids.splice(at - 1, 0, o!);
    put(ids);
    said.value = w('ranked', { name: nameOf(o!), n: at });
    void focusOn(at > 1 ? '.l-rank-up button' : '.l-rank-remove button', at > 1 ? at - 2 : 0);
}
</script>

<template>
    <Field
        v-slot="{ id }"
        group="group"
        v-bind="{ label, labelLang, hideLabel, error, required }"
        :hint="most < options.length ? w('rank_hint_some', { n: most }) : w('rank_hint')"
    >
        <div :id="id" ref="box" class="l-rank">
            <ol v-if="order.length" class="l-rank-list" :aria-label="w('your_order')">
                <li v-for="(o, i) in order" :key="o.id" class="l-rank-item">
                    <span class="l-rank-place ui-num">{{ formatNumber(i + 1) }}</span>
                    <img v-if="o.picture" class="l-rank-picture" :src="pictureUrl(o.picture)" alt="" />
                    <span class="l-rank-name" dir="auto" :lang="theirs">{{ nameOf(o) }}</span>
                    <span v-if="i > 0" class="l-rank-up"
                        ><IconButton
                            :icon="iconArrowUpward"
                            :label="w('rank_up', { name: nameOf(o) })"
                            @click="up(i)"
                    /></span>
                    <span class="l-rank-remove"
                        ><IconButton
                            :icon="iconClose"
                            :label="w('rank_remove', { name: nameOf(o) })"
                            @click="remove(o, i)"
                    /></span>
                </li>
            </ol>
            <ul v-if="rest.length && !full" class="l-rank-list" :aria-label="w('not_ranked')">
                <li v-for="(o, i) in rest" :key="o.id">
                    <button
                        type="button"
                        class="l-rank-item l-rank-add ui-press"
                        :aria-label="w('rank_add', { name: nameOf(o), n: order.length + 1 })"
                        @click="add(o, i)"
                    >
                        <span class="l-rank-place l-rank-free" />
                        <img v-if="o.picture" class="l-rank-picture" :src="pictureUrl(o.picture)" alt="" />
                        <span class="l-rank-name" dir="auto" :lang="theirs">{{ nameOf(o) }}</span>
                    </button>
                </li>
            </ul>
            <p class="ui-visually-hidden" role="status">{{ said }}</p>
        </div>
    </Field>
</template>

<style>
.l-rank,
.l-rank-list {
    display: grid;
    gap: var(--kds-space-8);
}

.l-rank-item {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    inline-size: 100%;
    min-block-size: var(--kds-size-row-1);
    padding: var(--kds-space-4) var(--kds-space-4) var(--kds-space-4) var(--kds-space-16);
    border: var(--kds-size-border) solid var(--kds-color-outline);
    border-radius: var(--kds-radius-m);
    font-size: var(--kds-type-body-l-size);
    font-weight: var(--kds-weight-hv-label);
    text-align: start;
}

ol > .l-rank-item {
    border-color: var(--kds-color-primary);
    outline: 1px solid var(--kds-color-primary);
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
}

.l-rank-place {
    display: grid;
    flex: none;
    place-items: center;
    inline-size: 1.75rem;
    block-size: 1.75rem;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-primary);
    color: var(--kds-color-on-primary);
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-weight-strong);
}

.l-rank-free {
    border: 2px dashed var(--kds-color-outline);
    background: transparent;
}

.l-rank-name {
    flex: 1;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.l-rank-picture {
    inline-size: 3rem;
    block-size: 3rem;
    border-radius: var(--kds-radius-s);
    object-fit: cover;
}
</style>
