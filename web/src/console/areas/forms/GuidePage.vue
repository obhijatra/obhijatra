<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, reactive } from 'vue';
import { loadExamples, templateURL } from '@/converter';
import { type OpenedForm, OpenForm } from '@/fill';
import Disclosure from '@/fill/parts/Disclosure.vue';
import { locale } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import { iconDownload } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import ExampleList from './ExampleList.vue';
import { languageFor } from './schema';
import SheetTable from './SheetTable.vue';
import { converted, g } from './words';

// "Your first form": from an empty spreadsheet to a form that works, and every type of question with
// an example to try. For people who have never written an XLSForm.
const { can, at, above } = useProject();
const examples = useAsync((signal) => loadExamples(signal));

const language = computed(() => (locale.value === 'bn' ? 'Bangla (bn)' : 'English (en)'));
const blank = computed(() => templateURL(`blank-form.${locale.value}.xlsx`));

/** Only the columns that are used, and of the wording only the reader's language. */
function shown(columns: readonly string[], rows: readonly (readonly string[])[]) {
    const keep = columns.flatMap((c, i) => {
        const [, of] = c.split('::');
        return (!of || of === language.value) && rows.some((r) => r[i]) ? [i] : [];
    });
    return {
        columns: keep.map((i) => columns[i]!.split('::')[0]!),
        rows: rows.map((r) => keep.map((i) => r[i] ?? '')),
    };
}

const RULES = ['required', 'relevant', 'constraint'];
const all = computed(() =>
    (examples.data?.examples ?? []).map((x) => ({
        ...x,
        rule: RULES.includes(x.id),
        survey: shown(examples.data!.columns, x.rows),
        list: x.choices.length ? shown(examples.data!.choiceColumns, x.choices) : null,
    })),
);
const kinds = computed(() => [
    { heading: g('types'), text: g('types_text'), rows: all.value.filter((x) => !x.rule) },
    { heading: g('rules'), text: g('rules_text'), rows: all.value.filter((x) => x.rule) },
]);
const about = (id: string) => {
    if (id === 'required' || id === 'relevant' || id === 'constraint') return g(`rule_${id}`);
    const key = `guide_type_${id}`;
    return converted.has(key) ? converted(key) : id;
};
/** The type as it is written in the spreadsheet, such as "select_one". */
const written = (id: string) => ({ group: 'begin_group', repeat: 'begin_repeat' })[id] ?? id;

/** An example that was filled in or closed begins again. */
const turns = reactive<Record<string, number>>({});
const noFiles = () => Promise.resolve(null);
const inReadersLanguage = ({ form, session }: OpenedForm) =>
    session.setLanguage(
        languageFor(
            form.languages.map((l) => l.name),
            session.language,
        ),
    );
</script>

<template>
    <PageHeader :title="g('title')" :note="g('note')" :above="above('forms')" />
    <PageSection :heading="g('steps')" :text="g('steps_text')">
        <ol class="c-steps">
            <li>
                <div class="ui-stack">
                    <p>{{ g('step_download') }}</p>
                    <div v-if="blank">
                        <Button kind="tonal" :icon="iconDownload" :href="blank" download>
                            {{ g('blank') }}
                        </Button>
                    </div>
                </div>
            </li>
            <li>
                <div class="ui-stack">
                    <p>{{ g('step_questions') }}</p>
                    <SheetTable
                        sheet="survey"
                        :columns="['type', 'name', 'label']"
                        :rows="[
                            ['text', 'respondent', g('ask_name')],
                            ['integer', 'members', g('ask_members')],
                            ['select_one water', 'water_source', g('ask_water')],
                        ]"
                    />
                    <p class="ui-muted">{{ g('step_questions_note') }}</p>
                </div>
            </li>
            <li>
                <div class="ui-stack">
                    <p>{{ g('step_choices') }}</p>
                    <SheetTable
                        sheet="choices"
                        :columns="['list_name', 'name', 'label']"
                        :rows="[
                            ['water', 'tube_well', g('water_tube_well')],
                            ['water', 'pond', g('water_pond')],
                            ['water', 'tap', g('water_tap')],
                        ]"
                    />
                </div>
            </li>
            <li>
                <div class="ui-stack">
                    <p>{{ g('step_settings') }}</p>
                    <SheetTable
                        sheet="settings"
                        :columns="['form_title', 'form_id']"
                        :rows="[[g('water_title'), 'water_points']]"
                    />
                </div>
            </li>
            <li>
                <div class="ui-stack">
                    <p>{{ g('step_add') }}</p>
                    <div v-if="can('form.edit')">
                        <Button :to="at('forms', 'new')">{{ g('add') }}</Button>
                    </div>
                </div>
            </li>
        </ol>
    </PageSection>
    <PageSection :heading="g('files')" :text="g('files_text')">
        <ExampleList :try="can('form.edit')" />
    </PageSection>
    <hr class="c-line" />
    <AsyncView :of="examples" :lines="8">
        <PageSection v-for="kind in kinds" :key="kind.heading" :heading="kind.heading" :text="kind.text">
            <ul class="guide-types">
                <li v-for="x in kind.rows" :key="x.id">
                    <Disclosure :label="about(x.id)">
                        <div class="ui-stack guide-example">
                            <p>
                                <template v-if="x.rule"
                                    >{{ converted(`guide_column_${x.id}` as 'guide_column_required') }}
                                </template>
                                {{ g(x.rule ? 'rule_is' : 'type_is') }} <code>{{ written(x.id) }}</code>
                            </p>
                            <SheetTable sheet="survey" v-bind="x.survey" />
                            <SheetTable v-if="x.list" sheet="choices" v-bind="x.list" />
                            <p class="ui-muted">{{ g('try') }}</p>
                            <div class="guide-try">
                                <OpenForm
                                    :key="turns[x.id] ?? 0"
                                    embedded
                                    purpose="preview"
                                    :source="{ xform: x.xform, files: noFiles }"
                                    :options="{ mode: 'new' }"
                                    @opened="inReadersLanguage"
                                    @leave="turns[x.id] = (turns[x.id] ?? 0) + 1"
                                />
                            </div>
                        </div>
                    </Disclosure>
                </li>
            </ul>
        </PageSection>
    </AsyncView>
    <hr class="c-line" />
    <PageSection :heading="g('languages')" :text="g('languages_text')">
        <SheetTable
            sheet="survey"
            :columns="['type', 'name', 'label::English (en)', 'label::Bangla (bn)']"
            :rows="[['text', 'respondent', 'What is your name?', 'আপনার নাম কী?']]"
        />
    </PageSection>
    <PageSection :heading="g('rows')" :text="g('rows_text')">
        <SheetTable
            sheet="survey"
            :columns="['type', 'name', 'label']"
            :rows="[['select_one_from_file households.csv', 'household', g('ask_household')]]"
        />
        <p>{{ g('rows_start') }}</p>
        <p>{{ g('rows_filter') }}</p>
        <p>{{ g('rows_forms') }}</p>
    </PageSection>
    <PageSection :heading="g('scripts')" :text="g('scripts_text')">
        <p>{{ g('scripts_old') }}</p>
        <p>{{ g('scripts_other') }}</p>
        <p>{{ g('scripts_turned') }}</p>
    </PageSection>
</template>

<style>
.guide-types {
    margin: 0;
    padding: 0;
    list-style: none;
}

.guide-types > li + li {
    border-block-start: 1px solid var(--kds-color-divider);
}

.guide-example {
    padding-block: var(--kds-space-8) var(--kds-space-24);
}

.guide-try {
    block-size: 27rem;
    max-inline-size: 24.5rem;
    overflow: hidden;
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}
</style>
