<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId } from 'vue';
import Button from '@/ui/Button.vue';
import PageSection from '../../parts/PageSection.vue';
import { problemText } from './choices/shown';
import TextCell from './choices/TextCell.vue';
import { useEditor } from './editor';
import FormulaInput from './FormulaInput.vue';
import { askable } from './model/formulas';
import { languagesOf } from './model/languages';
import { problemsAt } from './model/problems';
import { setSetting, settingOf, settingsIn } from './model/settings';
import Notes from './question/Notes.vue';
import { unsaid } from './question/opened';
import RowsPart from './RowsPart.vue';
import { useSession } from './session';
import KeptFields from './settings/KeptFields.vue';
import OtherSettings from './settings/OtherSettings.vue';
import { c } from './words';

// The settings of the whole form.
const editor = useEditor();
const session = useSession();

const text = (key: string) => settingOf(editor.book, key);
const put = (key: string, value: string) =>
    editor.change((book) => setSetting(book, key, value), `setting ${key}`);
const found = (key: string) =>
    problemsAt(session.problems, { key }).filter(({ spot }) => spot.role === 'settings');
const wrong = (key: string) => {
    const one = found(key).find(({ problem }) => problem.severity === 'error');
    return one && problemText(one.problem);
};

/** Once it is published, devices and records know the form by its ID. */
const known = computed(() => session.published.formId);
const strange = computed(() => !!known.value && text('form_id') !== known.value);
const idField = useId();
function putBack() {
    put('form_id', known.value);
    document.getElementById(idField)?.focus();
}

/** The end of the form, where every answer is there. No question has this number. */
const END = -1;

/** How two answers become one name, with two questions of this form that people answer. */
const joined = computed(() => {
    const asked = askable(editor.outline, undefined, 'instance_name');
    const [first, second] = asked.filter(({ type }) => /^(text|integer|date)$/.test(type));
    return second && `concat(\${${first!.name}}, ' ', \${${second.name}})`;
});

const OWN = ['form_title', 'form_id', 'version', 'instance_name'];
const others = computed(() =>
    settingsIn(editor.book).filter(({ key }) => {
        if (key !== 'default_language') return !OWN.includes(key);
        // Chosen on the page of languages, unless it names one that the form does not have.
        const main = text(key);
        return !!main && !languagesOf(editor.book).some((x) => x.title === main);
    }),
);
</script>

<template>
    <div>
        <PageSection :heading="c('form')">
            <TextCell
                :model-value="text('form_title')"
                :label="c('form_title')"
                :hint="c('form_title_text')"
                :error="wrong('form_title')"
                @update:model-value="put('form_title', $event)"
            />
            <TextCell
                :id="idField"
                code
                autocapitalize="none"
                autocomplete="off"
                spellcheck="false"
                :model-value="text('form_id')"
                :label="c('form_id')"
                :hint="c(known ? 'form_id_fixed' : 'form_id_text')"
                :error="strange ? c('form_id_other', { id: known }) : wrong('form_id')"
                :readonly="!!known && !strange"
                @update:model-value="put('form_id', $event)"
            />
            <div v-if="strange">
                <Button @click="putBack">{{ c('form_id_back', { id: known }) }}</Button>
            </div>
            <TextCell
                code
                autocomplete="off"
                :model-value="text('version')"
                :label="c('version')"
                :hint="c('version_text')"
                :error="wrong('version')"
                @update:model-value="put('version', $event)"
            />
        </PageSection>
        <PageSection :heading="c('record_name')" :text="c('record_name_text')">
            <FormulaInput
                :id="END"
                column="instance_name"
                :label="c('record_name')"
                :model-value="text('instance_name')"
                @update:model-value="put('instance_name', $event)"
            />
            <p v-if="joined" class="ui-muted">{{ c('record_name_join', { example: joined }) }}</p>
            <Notes
                :found="
                    unsaid(found('instance_name'), text('instance_name'), editor.book, END, 'instance_name')
                "
            />
        </PageSection>
        <PageSection :heading="c('kept')" :text="c('kept_text')">
            <KeptFields />
        </PageSection>
        <PageSection :heading="c('rows')" :text="c('rows_text')">
            <RowsPart />
        </PageSection>
        <PageSection v-if="others.length" :heading="c('other_settings')" :text="c('other_settings_text')">
            <OtherSettings :columns="others" />
        </PageSection>
    </div>
</template>
