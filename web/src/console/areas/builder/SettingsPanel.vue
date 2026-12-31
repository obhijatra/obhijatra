<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatList } from '@/lib/i18n';
import { useEditor } from './editor';
import FormulaField from './FormulaField.vue';
import { namesIn } from './model/names';
import { textFor } from './model/questions';
import { infoOf } from './model/types';
import { otherCells } from './question/columns';
import ConditionField from './question/ConditionField.vue';
import DefaultField from './question/DefaultField.vue';
import LookField from './question/LookField.vue';
import { readLooks } from './question/looks';
import MoreMedia from './question/MoreMedia.vue';
import NameField from './question/NameField.vue';
import { needOf } from './question/need';
import NeedField from './question/NeedField.vue';
import Notes from './question/Notes.vue';
import { COLUMNS, columnsShown, isEveryday, type Setting, settingsOf } from './question/offered';
import { provideFields, useFound, useLanguages } from './question/opened';
import OtherColumns from './question/OtherColumns.vue';
import ParameterFields from './question/ParameterFields.vue';
import { otherParameters, parameterOf } from './question/parameters';
import SettingBox from './question/SettingBox.vue';
import { startOptions } from './question/starts';
import TimesField from './question/TimesField.vue';
import TriggerField from './question/TriggerField.vue';
import TypeField from './question/TypeField.vue';
import WordingField from './question/WordingField.vue';
import { ruleInWords } from './ruleWords';
import { oneLine, titleOf } from './titles';
import { lookName, parameterName, parameterValue } from './typeWords';
import { q } from './words';

// The settings of the open item, whatever it is: those that everybody needs at once, the others closed, each with what
// is set in it.
const editor = useEditor();
const item = computed(() => editor.item);
const info = computed(() => item.value && infoOf(item.value));
const { current } = useLanguages();
const text = (column: string, language?: string | null) =>
    item.value ? textFor(editor.book, item.value, column, language) : '';

const settings = computed(() =>
    item.value && info.value ? settingsOf(item.value, info.value, (column) => !!text(column)) : [],
);
const everyday = computed(() => settings.value.filter(isEveryday));
const closed = computed(() => settings.value.filter((setting) => !isEveryday(setting)));
/** All cells of a block stand in its table. */
const others = computed(() =>
    item.value && info.value && item.value.kind !== 'block'
        ? otherCells(editor.book, item.value, columnsShown(item.value, info.value, settings.value))
        : [],
);

const HEADINGS = { group: 'settings_group', repeat: 'settings_repeat' } as const;
const heading = computed(() => q(HEADINGS[item.value?.kind as 'group'] ?? 'settings'));
const found = useFound(() => item.value!);
const labels = computed((): Record<Setting, string> => ({
    required: q('set_required'),
    scale: q('set_scale'),
    times: q('set_repeat_count'),
    relevant: q('set_relevant'),
    constraint: q('set_constraint'),
    calculation: q('set_calculation'),
    default: q('set_default'),
    look: q('set_appearance'),
    parameters: q('set_parameters'),
    media: q('set_media'),
    guidance: q('set_guidance_hint'),
    read_only: q('set_read_only'),
    trigger: q('set_trigger'),
}));

/** Things of different kinds, which are no sentence. */
const each = (words: readonly string[]) => words.join(' · ');

/** What is set, in words; empty when nothing is. */
function said(setting: Setting): string {
    const its = text(COLUMNS[setting][0]!);
    switch (setting) {
        case 'relevant':
        case 'constraint':
            return ruleInWords(its, setting, editor.book, item.value!.id, current.value);
        case 'read_only':
            return needOf(its) === 'no'
                ? ''
                : needOf(its) === 'yes'
                  ? q('read_only_yes')
                  : ruleInWords(its, setting, editor.book, item.value!.id, current.value);
        case 'default': {
            const choices = startOptions(editor.book, item.value!, current.value);
            const named = its.split(/\s+/).map((code) => choices?.find(({ value }) => value === code)?.label);
            return choices && its && named.every(Boolean) ? formatList(named as string[]) : its;
        }
        case 'look': {
            const { main, extras, others: more } = readLooks(info.value!, its);
            const words = [main, ...extras.filter(({ on }) => on).map(({ value }) => value)].filter(Boolean);
            return each([...words.map(lookName), ...(more ? [more] : [])]);
        }
        case 'parameters': {
            const known = info.value!.parameters.flatMap(({ name, kind }) => {
                const value = parameterOf(its, name);
                if (!value || (kind === 'yes_no' && value.toLowerCase() !== 'true')) return [];
                return kind === 'yes_no'
                    ? [parameterName(name)]
                    : [q('pair', { name: parameterName(name), value: parameterValue(name, value) })];
            });
            const rest = otherParameters(
                its,
                info.value!.parameters.map(({ name }) => name),
            );
            return each([...known, ...(rest ? [rest] : [])]);
        }
        case 'media':
            return each([...(its ? [its] : []), ...(text('autoplay') ? [q('media_autoplay')] : [])]);
        case 'guidance':
            return oneLine(text('guidance_hint', current.value) || its);
        case 'trigger': {
            const names = namesIn(its).map(
                (name) => titleOf(editor.book, editor.outline.byName.get(name)?.[0], current.value) || name,
            );
            return names.length ? q('trigger_when', { questions: formatList(names, 'disjunction') }) : its;
        }
        default:
            return its;
    }
}
const boxes = computed(() =>
    closed.value.map((setting) => {
        const words = said(setting);
        return {
            setting,
            summary: words || q(`none_${setting as 'relevant'}`),
            filled: !!words,
        };
    }),
);
const filled = computed(() => others.value.filter((cell) => cell.text).length);

const fields = provideFields();
defineExpose({
    /** Opens what holds this setting, such as "constraint", and puts the keyboard there. False: it is not here. */
    focus: (key: string, language?: string | null): boolean => fields.focus(key, language),
});
</script>

<template>
    <section v-if="item && info && item.kind !== 'stray'" class="q-settings" :aria-label="heading">
        <h2 class="ui-title-s">{{ heading }}</h2>
        <div class="q-everyday">
            <TypeField v-if="item.kind !== 'block'" :item="item" :info="info" />
            <NameField :item="item" />
            <template v-for="setting in everyday" :key="setting">
                <NeedField v-if="setting === 'required'" :item="item" column="required" />
                <ParameterFields v-else-if="setting === 'scale'" :item="item" :info="info" />
                <TimesField v-else :item="item" />
                <Notes
                    v-if="setting !== 'times'"
                    :found="
                        found.besides(COLUMNS[setting]).filter(({ spot }) => spot.key !== 'required_message')
                    "
                />
            </template>
        </div>
        <div>
            <SettingBox
                v-for="{ setting, summary, filled: on } in boxes"
                :key="setting"
                :name="setting"
                :item="item"
                :label="labels[setting]"
                :summary="summary"
                :filled="on"
                :columns="COLUMNS[setting]"
            >
                <ConditionField
                    v-if="setting === 'relevant' || setting === 'constraint'"
                    :item="item"
                    :column="setting"
                />
                <FormulaField
                    v-else-if="setting === 'calculation'"
                    :id="item.id"
                    column="calculation"
                    :label="labels.calculation"
                />
                <DefaultField v-else-if="setting === 'default'" :item="item" :info="info" />
                <LookField v-else-if="setting === 'look'" :item="item" :info="info" />
                <ParameterFields v-else-if="setting === 'parameters'" :item="item" :info="info" />
                <MoreMedia v-else-if="setting === 'media'" :item="item" />
                <WordingField
                    v-else-if="setting === 'guidance'"
                    :item="item"
                    column="guidance_hint"
                    :label="q('guidance_text')"
                />
                <NeedField v-else-if="setting === 'read_only'" :item="item" column="read_only" />
                <TriggerField v-else :item="item" />
            </SettingBox>
            <SettingBox
                v-if="others.length"
                name="more"
                :item="item"
                :label="q('set_more')"
                :summary="q('more_filled', { n: filled })"
                :filled="filled > 0"
                :columns="[]"
            >
                <OtherColumns :item="item" :cells="others" />
            </SettingBox>
        </div>
    </section>
</template>

<style>
.q-settings,
.q-everyday {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--kds-space-16);
}
</style>
