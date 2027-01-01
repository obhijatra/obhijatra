<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import { toLatinDigits } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Combobox from '@/ui/Combobox.vue';
import DateField from '@/ui/DateField.vue';
import Field from '@/ui/Field.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { fromIso } from '@/ui/use/dates';
import TextCell from '../choices/TextCell.vue';
import { useEditor } from '../editor';
import FormulaField from '../FormulaField.vue';
import type { Item } from '../model/outline';
import type { TypeInfo } from '../model/types';
import { q } from '../words';
import { useCells } from './opened';
import { isWorkedOut, NOW, startOptions } from './starts';

// The answer that is there when the question opens. People can change it.
const props = defineProps<{ item: Item; info: TypeInfo }>();
const editor = useEditor();
const cells = useCells(() => props.item);
const text = computed(() => cells.text('default'));
const now = computed(() => NOW[props.item.type]);

const saysNow = (its: string) => !!now.value && its.replace(/\s/g, '') === now.value;
const isNow = computed(() => saysNow(text.value));
const isFormula = () => isWorkedOut(text.value) && !isNow.value;
const formula = ref(isFormula());
/** While somebody types, one field does not take the place of the other below the keyboard. */
const root = useTemplateRef<HTMLElement>('root');
const look = () => (formula.value = isFormula());
const within = () => !!root.value?.contains(document.activeElement);
watch(text, () => within() || look());
/** Asked a moment later: a button that goes when it is pressed gives the keyboard to the field in its place. */
const left = () => setTimeout(() => text.value && !within() && look());

const field = useTemplateRef<{ focus(): void }>('field');
async function work() {
    formula.value = true;
    await nextTick();
    field.value?.focus();
}
function fixed() {
    formula.value = false;
    cells.write('default', '');
}

const choices = computed(() => startOptions(editor.book, props.item, editor.language));
/** A code that is not in the list any more stays to be seen. */
const options = computed(() => {
    const all = choices.value ?? [];
    return !text.value || all.some(({ value }) => value === text.value)
        ? all
        : [{ value: text.value, label: text.value }, ...all];
});
const codes = computed(() => text.value.split(/\s+/).filter(Boolean));
const tick = (code: string, on: boolean) => {
    const order = options.value.map(({ value }) => value);
    const next = on ? [...codes.value, code] : codes.value.filter((one) => one !== code);
    cells.write('default', next.sort((a, b) => order.indexOf(a) - order.indexOf(b)).join(' '));
};
const FEW = 30;

const isNumber = computed(() => props.info.family === 'number');
/** Nothing, the moment of filling in, or one certain day or time. */
const certain = ref(false);
const when = computed({
    get: () => (isNow.value ? 'now' : text.value || certain.value ? 'certain' : 'nothing'),
    set: (to) => {
        certain.value = to === 'certain';
        cells.choose('default', (before) =>
            to === 'now' ? now.value! : to === 'certain' && !saysNow(before) ? before : '',
        );
    },
});
const whens = computed(() => [
    { value: 'nothing', label: q('start_nothing') },
    { value: 'now', label: q(props.item.type === 'date' ? 'start_today' : 'start_now') },
    { value: 'certain', label: q(props.item.type === 'date' ? 'start_day' : 'start_time') },
]);
/** A day that cannot be read is none, and its field stays to say so. */
function day(iso: string | null) {
    certain.value = true;
    cells.write('default', iso ?? '');
}
const EXAMPLES: Record<string, string> = { time: '08:30', dateTime: '2026-12-26T08:30' };
</script>

<template>
    <div ref="root" class="q-need" @focusout="left">
        <p class="ui-caption ui-muted">{{ q('start_text') }}</p>
        <FormulaField v-if="formula" :id="item.id" ref="field" column="default" :label="q('set_default')" />
        <template v-else-if="now">
            <RadioGroup v-model="when" hide-label :label="q('set_default')" :options="whens" />
            <DateField
                v-if="when === 'certain' && item.type === 'date' && (!text || fromIso(text))"
                :label="q('start_day')"
                :model-value="text || null"
                @update:model-value="day"
            />
            <TextCell
                v-else-if="when === 'certain'"
                :label="q(item.type === 'date' ? 'start_day' : 'start_time')"
                :placeholder="EXAMPLES[item.type]"
                :model-value="text"
                @update:model-value="cells.write('default', toLatinDigits($event), null, true)"
            />
        </template>
        <template v-else-if="choices && item.type === 'select_one'">
            <Select
                v-if="options.length <= FEW"
                :label="q('set_default')"
                hide-label
                :options="[{ value: '', label: q('start_nothing') }, ...options]"
                :model-value="text"
                @update:model-value="cells.write('default', $event ?? '')"
            />
            <Combobox
                v-else
                clearable
                :label="q('set_default')"
                hide-label
                :options="options"
                :model-value="text || null"
                @update:model-value="cells.write('default', $event ?? '')"
            />
        </template>
        <Field
            v-else-if="
                choices &&
                choices.length <= FEW &&
                codes.every((code) => choices!.some((c) => c.value === code))
            "
            group="group"
            hide-label
            :label="q('set_default')"
        >
            <Checkbox
                v-for="{ value, label } in choices"
                :key="value"
                :label="label"
                :model-value="codes.includes(value)"
                @update:model-value="tick(value, $event)"
            />
        </Field>
        <TextCell
            v-else
            :label="q('set_default')"
            hide-label
            :model-value="text"
            :inputmode="isNumber ? 'decimal' : undefined"
            @update:model-value="
                cells.write('default', isNumber ? toLatinDigits($event) : $event, null, true)
            "
        />
        <Button v-if="!formula" kind="text" class="q-flush" @click="work">{{ q('start_formula') }}</Button>
        <Button v-else kind="text" class="q-flush" @click="fixed">{{ q('start_fixed') }}</Button>
    </div>
</template>
