<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref } from 'vue';
import Button from '@/ui/Button.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import OwnNameField from '../choices/OwnNameField.vue';
import { sayGone, shownLanguage } from '../choices/shown';
import { useEditor } from '../editor';
import FormulaInput from '../FormulaInput.vue';
import {
    addChooser,
    chosenIn,
    choosersOf,
    type Doing,
    placeOfWritten,
    removeWritten,
    renameWritten,
    setDoing,
    setWritten,
    type Written,
    writtenNameProblem,
    writtenOf,
} from '../model/entities';
import { idOf, sheetOf } from '../model/sheets';
import Notes from '../question/Notes.vue';
import { unsaid } from '../question/opened';
import RuleInput from '../RuleInput.vue';
import { askedTitle } from '../ruleWords';
import { useSession } from '../session';
import { isFreeTable } from '../tables';
import { c } from '../words';
import AnswerColumns from './AnswerColumns.vue';

// What the form does with one shared list: which row it writes, when, and what goes into it.
const props = defineProps<{ written: Written }>();
const editor = useEditor();
const session = useSession();

const shared = computed(() => session.lists.find((x) => x.name === props.written.list));
const title = computed(() => shared.value?.title || props.written.list);

/** A name that the converter refuses can be put right here. All others stay: rows are in the list already. */
const wrong = computed(() => !!writtenNameProblem(props.written.list, 'list'));
const others = computed(() => new Set(writtenOf(editor.book).map((x) => x.list)));
const known = computed(() =>
    session.lists
        .filter((x) => !others.value.has(x.name))
        .map((x) => ({ value: x.name, label: x.title || x.name, hint: x.name })),
);
const rename = (to: string) => editor.change((book) => renameWritten(book, props.written.id, to));

const doing = computed({
    get: () => props.written.doing,
    set: (to: Doing) => choose(to, chooser.value || choosers.value[0]?.name || ''),
});
const choosers = computed(() => choosersOf(editor.book, props.written.list));
const chooser = computed(() => chosenIn(props.written.which));
/** The form has, or had, a table of its own under the name that the rows of this list have to have. */
const ownTable = computed(() => {
    if (props.written.doing !== 'adds') return '';
    const name = `${props.written.list}.csv`;
    // Where a question asks for these rows, and nothing has ever come, nothing is taken away from it.
    const isOpen = choosers.value.length && !session.had.has(name);
    // From the first question with these rows on, the name means them, also after that question has gone.
    const first = editor.states.findIndex((book) => choosersOf(book, props.written.list).length);
    const before = first < 0 ? editor.states : editor.states.slice(0, first);
    return isOpen || isFreeTable(session, before, name, shared.value?.id) ? '' : name;
});
/** Somebody has written a formula that says which row it is. */
const byFormula = computed(() => !!props.written.which && !chooser.value);

/** To change a row people have to choose it first. Without a question for that the form gets one. */
function choose(to: Doing, question: string) {
    const { id, list } = props.written;
    if (to === 'adds' || question || byFormula.value) {
        editor.change((book) => setDoing(book, id, to, question));
        return;
    }
    if (shared.value) session.useList(`${list}.csv`, shared.value.id);
    editor.change((book) => {
        const ask = c('rows_ask', { list: title.value });
        const made = addChooser(book, list, ask, shownLanguage(editor));
        return setDoing(made.book, id, to, made.name);
    });
}

const put = (key: string, text: string, typing = '') =>
    editor.change(
        (book) => setWritten(book, props.written.id, key, text),
        `${key} ${props.written.id} ${typing}`,
    );

/** Where its formulas stand: in the repeat whose answers they use, or at the end of the form. */
const place = computed(() => placeOfWritten(editor.book, props.written.list));

/** "Change it, or else add one" writes its conditions itself. */
const usual = computed(() => {
    const { doing: now, createIf, updateIf } = props.written;
    const answer = `\${${chooser.value}}`;
    return now === 'both' && createIf === `${answer} = ''` && updateIf === `${answer} != ''`;
});
const conditions = computed(() => {
    const { doing: now, createIf, updateIf } = props.written;
    if (usual.value) return [];
    return [
        ...(now !== 'changes' ? [{ key: 'create_if', text: createIf, label: c('rows_add_if') }] : []),
        ...(now !== 'adds' ? [{ key: 'update_if', text: updateIf, label: c('rows_change_if') }] : []),
    ];
});
/** A condition that was asked for stays open, also while it is empty. */
const asked = ref(new Set<string>());
const rules: Record<string, { focus(): void } | null> = {};
async function ask(key: string) {
    asked.value.add(key);
    await nextTick();
    rules[key]?.focus();
}
function putRule(key: string, text: string, typing: string) {
    asked.value.add(key);
    put(key, text, typing);
}

/** The converter names the row; here it is this list. What the fields below say themselves is left out. */
const found = computed(() => {
    const all = session.problems.filter(
        ({ problem, spot }) =>
            spot.role === 'entities' &&
            idOf(sheetOf(editor.book, 'entities')!.rows[(problem.at?.row ?? 0) - 2] ?? { cells: [] }) ===
                props.written.id,
    );
    const shown = [
        { key: 'label', text: props.written.label },
        ...(byFormula.value ? [{ key: 'entity_id', text: props.written.which }] : []),
        ...conditions.value,
    ];
    return shown.reduce((rest, { key, text }) => unsaid(rest, text, editor.book, place.value, key), all);
});

function remove() {
    const { id } = props.written;
    const name = title.value;
    editor.change((book) => removeWritten(book, id));
    sayGone(editor, c('rows_removed', { list: name }));
}
</script>

<template>
    <section class="ui-stack written-list" :aria-label="title">
        <div class="written-head">
            <h3 class="ui-label">
                {{ title }} <code v-if="title !== written.list" class="ui-muted">{{ written.list }}</code>
            </h3>
            <Button kind="danger-text" class="c-flush" @click="remove">{{ c('rows_remove') }}</Button>
        </div>
        <Notes :found="found" />
        <OwnNameField
            v-if="wrong"
            :model-value="written.list"
            :label="c('rows_list')"
            :hint="c('rows_list_text')"
            :known="known"
            :fits="(name) => !writtenNameProblem(name, 'list') && !others.has(name)"
            :own="c('rows_list_new')"
            @update:model-value="rename"
        />
        <RadioGroup
            v-model="doing"
            :label="c('rows_doing')"
            :options="[
                { value: 'adds', label: c('rows_adds') },
                { value: 'changes', label: c('rows_changes'), disabled: !!ownTable },
                { value: 'both', label: c('rows_both'), disabled: !!ownTable },
            ]"
        />
        <p v-if="ownTable" class="ui-muted ui-caption">{{ c('rows_own_table', { file: ownTable }) }}</p>
        <div v-if="doing !== 'adds' && byFormula" class="ui-stack-s">
            <h4 class="ui-label">{{ c('rows_which') }}</h4>
            <FormulaInput
                :id="place"
                column="entity_id"
                :label="c('rows_which')"
                :model-value="written.which"
                @update:model-value="put('entity_id', $event)"
            />
        </div>
        <Select
            v-else-if="doing !== 'adds'"
            :model-value="chooser"
            :label="c('rows_which')"
            :options="
                choosers.map((x) => ({
                    value: x.name,
                    label: askedTitle(editor.book, x, shownLanguage(editor)),
                }))
            "
            @update:model-value="choose(doing, $event ?? '')"
        />
        <div class="ui-stack-s">
            <h4 class="ui-label">{{ c('rows_label') }}</h4>
            <p class="ui-muted ui-caption">
                {{ c(doing === 'changes' ? 'rows_label_kept' : 'rows_label_text') }}
            </p>
            <FormulaInput
                :id="place"
                column="label"
                :label="c('rows_label')"
                :model-value="written.label"
                @update:model-value="put('label', $event)"
            />
        </div>
        <AnswerColumns :list="written.list" :known="shared?.properties ?? []" />
        <div v-for="x in conditions" :key="x.key" class="ui-stack-s">
            <template v-if="x.text || asked.has(x.key)">
                <h4 class="ui-label">{{ x.label }}</h4>
                <RuleInput
                    :ref="(el) => (rules[x.key] = el as { focus(): void } | null)"
                    :id="place"
                    :column="x.key"
                    :label="x.label"
                    :model-value="x.text"
                    @update:model-value="(text, typing) => putRule(x.key, text, typing)"
                />
            </template>
            <div v-else>
                <Button kind="text" class="c-flush" @click="ask(x.key)">{{
                    c(x.key === 'create_if' ? 'rows_add_some' : 'rows_change_some')
                }}</Button>
            </div>
        </div>
    </section>
</template>

<style>
.written-list {
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-m);
}

.written-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-4) var(--kds-space-16);
    overflow-wrap: anywhere;
}
</style>
