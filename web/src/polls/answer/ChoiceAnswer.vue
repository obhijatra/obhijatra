<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId, watch } from 'vue';
import type { LiveOption } from '@/lib/api/types.gen';
import Field from '@/ui/Field.vue';
import '@/ui/styles/choice.css';
import '@/ui/styles/box.css';
import { pictureUrl, shuffled, type Asked, type Value } from '../room';
import { howMany } from '../value';
import { theirs, w } from '../words';

// Choosing one or several options, and saying something else where that is possible.
const props = defineProps<{
    asked: Asked;
    label: string;
    labelLang?: string | undefined;
    hideLabel?: boolean | undefined;
    error?: string | undefined;
    required?: boolean | undefined;
    /** For options in another order for each participant. */
    seed?: string | undefined;
}>();
const model = defineModel<Value>({ required: true });
const name = useId();

const c = computed(() => props.asked.content);
const many = computed(() => (c.value.max ?? 1) > 1);
const options = computed<readonly LiveOption[]>(() => {
    const all = c.value.options ?? [];
    return c.value.shuffle && props.seed ? shuffled(all, `${props.seed} ${props.asked.id}`) : all;
});
const chosen = computed(() => model.value.options ?? []);
/** The box for own words is ticked, also while nothing is written in it yet. */
const others = computed(() => model.value.other !== undefined);
const count = computed(() => chosen.value.length + (others.value ? 1 : 0));
const full = computed(() => many.value && count.value >= (c.value.max ?? 1));

function choose(id: string, on: boolean) {
    if (!many.value) model.value = { options: [id] };
    else
        model.value = {
            ...model.value,
            options: on
                ? [...chosen.value.filter((x) => x !== id), id]
                : chosen.value.filter((x) => x !== id),
        };
}

function own(on: boolean) {
    if (!many.value) model.value = { options: [], other: '' };
    else if (on) model.value = { options: chosen.value, other: '' };
    else model.value = { options: chosen.value };
}

// An option can go while somebody is choosing.
watch(options, (now) => {
    const there = chosen.value.filter((id) => now.some((o) => o.id === id));
    if (there.length !== chosen.value.length) model.value = { ...model.value, options: there };
});
</script>

<template>
    <Field
        v-slot="{ id }"
        :group="many ? 'group' : 'radiogroup'"
        v-bind="{ label, labelLang, hideLabel, error, required }"
        :hint="howMany(c) || undefined"
    >
        <div :id="id" class="l-options">
            <div
                v-for="o in options"
                :key="o.id"
                :class="[
                    'ui-check ui-check-row l-option',
                    { 'ui-check-off': full && !chosen.includes(o.id) },
                ]"
            >
                <label class="ui-check-label">
                    <input
                        :type="many ? 'checkbox' : 'radio'"
                        class="ui-check-input"
                        :name="name"
                        :checked="chosen.includes(o.id)"
                        :disabled="full && !chosen.includes(o.id)"
                        @change="choose(o.id, ($event.target as HTMLInputElement).checked)"
                    />
                    <span v-if="many" class="ui-check-box" aria-hidden="true"
                        ><svg viewBox="0 0 18 18"><path d="M4 9.5l3.2 3.2L14 6" /></svg
                    ></span>
                    <span v-else class="ui-radio-dot" aria-hidden="true" />
                    <span class="ui-check-text l-option-text" dir="auto" :lang="theirs">
                        <img v-if="o.picture" class="l-option-picture" :src="pictureUrl(o.picture)" alt="" />
                        {{ o.text || w('picture_n', { n: (c.options ?? []).indexOf(o) + 1 }) }}
                    </span>
                </label>
            </div>
            <div v-if="c.other" class="l-other">
                <div :class="['ui-check ui-check-row', { 'ui-check-off': full && !others }]">
                    <label class="ui-check-label">
                        <input
                            :type="many ? 'checkbox' : 'radio'"
                            class="ui-check-input"
                            :name="name"
                            :checked="others"
                            :disabled="full && !others"
                            @change="own(($event.target as HTMLInputElement).checked)"
                        />
                        <span v-if="many" class="ui-check-box" aria-hidden="true"
                            ><svg viewBox="0 0 18 18"><path d="M4 9.5l3.2 3.2L14 6" /></svg
                        ></span>
                        <span v-else class="ui-radio-dot" aria-hidden="true" />
                        <span class="ui-check-text">{{ w('something_else') }}</span>
                    </label>
                </div>
                <span v-if="others" class="ui-box">
                    <input
                        type="text"
                        autocomplete="off"
                        maxlength="200"
                        :aria-label="w('something_else_label')"
                        :placeholder="w('something_else_label')"
                        :value="model.other"
                        @input="
                            model = {
                                options: chosen,
                                other: ($event.target as HTMLInputElement).value,
                            }
                        "
                    />
                </span>
            </div>
        </div>
        <p v-if="many" class="ui-field-note" role="status">
            {{ count ? w('chosen_n', { n: count }) : '' }}
        </p>
    </Field>
</template>

<style>
.l-options {
    display: grid;
    gap: var(--kds-space-8);
}

.l-option-text {
    display: flex;
    flex: 1;
    align-items: center;
    gap: var(--kds-space-12);
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.l-option-picture {
    inline-size: 4.5rem;
    block-size: 4.5rem;
    border-radius: var(--kds-radius-s);
    object-fit: cover;
}

.l-other {
    display: grid;
    gap: var(--kds-space-8);
}
</style>
