<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { ListName } from '@/lib/api/types.gen';
import { formatList } from '@/lib/i18n';
import { matches } from '@/lib/search';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import FileDrop from '@/ui/FileDrop.vue';
import { iconAdd, iconChecklist, iconDatabase, iconDescription, iconReplay } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import SearchField from '@/ui/SearchField.vue';
import { showSnack } from '@/ui/snackbar';
import { problemText } from '../../forms/problems';
import { useEditor } from '../editor';
import { newList } from '../model/choices';
import { asksFor } from '../model/files';
import {
    chooseSource,
    isFileOfChoices,
    repeatedAnswers,
    repeatedIn,
    type Source,
    sourceOf,
    tableName,
} from '../model/source';
import { named } from '../question/media';
import { useSession } from '../session';
import { titleOf, wordingOf as titleWording } from '../titles';
import { c } from '../words';
import { listLines, shownLanguage } from './shown';

// Where the choices of a question come from: a list of this form, a file, a shared list of the project, or the
// answers of a repeat.
const props = defineProps<{ id: number }>();
const emit = defineEmits<{ chosen: [] }>();
const open = defineModel<boolean>('open', { required: true });
const editor = useEditor();
const session = useSession();

const item = computed(() => editor.outline.byId.get(props.id));
const language = computed(() => shownLanguage(editor));
const now = computed(() => (item.value ? { kind: sourceOf(item.value), from: item.value.list } : null));
/** A question of a type for tables that has none yet: what stands in the form is for other types. */
const tables = computed(() => now.value?.kind === 'file' && !now.value.from);
const isNow = (kind: Source, from: string) =>
    now.value?.kind === kind && (kind === 'repeat' ? repeatedIn(now.value.from) : now.value.from) === from;

const search = ref('');
watch(open, () => (search.value = ''));
const lists = computed(() => (open.value ? listLines(editor) : []));
const found = computed(() => lists.value.filter((x) => matches(`${x.title}\n${x.name}`, search.value)));

// A ranking can only have choices that stand in the form.
const ranks = computed(() => item.value?.type === 'rank');
const files = computed(() =>
    session.files.filter((x) => isFileOfChoices(x.name) && !x.list).map((x) => x.name),
);
const answers = computed(() => (open.value && item.value ? repeatedAnswers(editor.book, item.value) : []));
const repeatOf = (id: number) => {
    for (let one = editor.outline.byId.get(id)?.parent; one; one = one.parent)
        if (one.kind === 'repeat') return titleWording(editor.book, one, language.value) || one.name;
    return '';
};

function choose(kind: Exclude<Source, 'external'>, from: string) {
    editor.change((book) => chooseSource(book, props.id, kind, from));
    open.value = false;
    emit('chosen');
}
function begin() {
    editor.change((book) => {
        const made = newList(book, item.value?.name || 'choices');
        return chooseSource(made.book, props.id, 'list', made.list);
    });
    open.value = false;
    emit('chosen');
}
/**
 * Whether the table can have this name without giving other choices to another question, also after undoing. `list` is
 * the shared list that stands behind it.
 */
function isFree(name: string, list?: string): boolean {
    const there = session.files.find((x) => x.name === name);
    if (there) return !!list && there.list === list;
    if (name === item.value?.list) return true;
    return session.had.has(name) ? !!list && session.had.get(name) === list : !asksFor(editor.book, name);
}
/** The file under which the rows of a shared list reach the devices. */
function fileOf({ id, name }: ListName): string {
    const there = session.files.find((x) => x.list === id && tableName(x.name) === x.name);
    if (there) return there.name;
    for (let n = 1; ; n++) {
        const file = n > 1 ? `${name}_${n}.csv` : `${name}.csv`;
        if (isFree(file, id)) return file;
    }
}
const shared = computed(() =>
    (open.value ? session.lists : []).map((x) => {
        const file = fileOf(x);
        // A question can ask for a table of this name that is not there yet.
        const isInUse = isNow('file', file) && session.files.some((y) => y.name === file && y.list === x.id);
        return { ...x, file, isInUse };
    }),
);
function share({ id, file }: ListName & { file: string }) {
    session.useList(file, id);
    choose('file', file);
}
function add([file]: File[]) {
    if (!file) return;
    const { type, lastModified } = file;
    // The question says the name in one word. A file that has this name already can belong to another question.
    const table = new File([file], tableName(file.name), { type, lastModified });
    const fresh = named(table, session.files, (name) => !isFree(name));
    session.addFiles([fresh]);
    choose('file', fresh.name);
}
/** One that came along with the form can have a name that a question cannot say. */
async function take(name: string) {
    if (tableName(name) === name) return choose('file', name);
    try {
        const content = await session.contentOf(name);
        if (content) add([new File([content], name)]);
    } catch (e) {
        showSnack(problemText(e));
    }
}
</script>

<template>
    <Dialog v-model:open="open" :title="c('source')">
        <div class="ui-stack-l">
            <section v-if="!tables" class="ui-stack-s">
                <h3 class="ui-label">{{ c('source_lists') }}</h3>
                <SearchField v-if="lists.length > 8" v-model="search" :label="c('source_search')" :wait="0" />
                <ul class="ui-list choice-sources">
                    <ListRow
                        v-for="x in found"
                        :key="x.name"
                        button
                        :icon="iconChecklist"
                        :title="x.title"
                        :note="x.note"
                        @press="choose('list', x.name)"
                    >
                        <template v-if="isNow('list', x.name)" #end>{{ c('source_now') }}</template>
                    </ListRow>
                </ul>
                <div>
                    <Button :icon="iconAdd" @click="begin">{{ c('source_new') }}</Button>
                </div>
            </section>
            <section v-if="!ranks" class="ui-stack-s">
                <h3 class="ui-label">{{ c('source_shared') }}</h3>
                <p class="ui-muted ui-caption">{{ c('source_shared_text') }}</p>
                <ul v-if="shared.length" class="ui-list choice-sources">
                    <ListRow
                        v-for="x in shared"
                        :key="x.id"
                        button
                        :icon="iconDatabase"
                        :title="x.title || x.name"
                        :note="x.file"
                        @press="share(x)"
                    >
                        <template v-if="x.isInUse" #end>{{ c('source_now') }}</template>
                    </ListRow>
                </ul>
                <p v-else>{{ c('source_shared_none') }}</p>
            </section>
            <section v-if="!ranks" class="ui-stack-s">
                <h3 class="ui-label">{{ c('source_file') }}</h3>
                <p class="ui-muted ui-caption">{{ c('source_file_text') }}</p>
                <ul v-if="files.length" class="ui-list choice-sources">
                    <ListRow
                        v-for="name in files"
                        :key="name"
                        button
                        :icon="iconDescription"
                        :title="name"
                        @press="take(name)"
                    >
                        <template v-if="isNow('file', name)" #end>{{ c('source_now') }}</template>
                    </ListRow>
                </ul>
                <FileDrop hide-label :label="c('source_file_add')" accept=".csv,.xml,.geojson" @files="add" />
            </section>
            <section v-if="answers.length && !tables" class="ui-stack-s">
                <h3 class="ui-label">{{ c('source_repeat') }}</h3>
                <p class="ui-muted ui-caption">{{ c('source_repeat_text') }}</p>
                <ul class="ui-list choice-sources">
                    <ListRow
                        v-for="x in answers"
                        :key="x.id"
                        button
                        :icon="iconReplay"
                        :title="titleOf(editor.book, x, language)"
                        :note="formatList([repeatOf(x.id)].filter(Boolean))"
                        @press="choose('repeat', x.name)"
                    >
                        <template v-if="isNow('repeat', x.name)" #end>{{ c('source_now') }}</template>
                    </ListRow>
                </ul>
            </section>
        </div>
    </Dialog>
</template>
