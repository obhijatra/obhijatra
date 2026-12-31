<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import {
    iconAdd,
    iconChecklist,
    iconContentCopy,
    iconDatabase,
    iconDescription,
    iconExpandMore,
    iconOpenInNew,
    iconReplay,
    iconSort,
    iconUploadFile,
} from '@/ui/icons/icons';
import Icon from '@/ui/Icon.vue';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import Belongs from './choices/Belongs.vue';
import ChoiceList from './choices/ChoiceList.vue';
import FileColumns from './choices/FileColumns.vue';
import ListSource from './choices/ListSource.vue';
import { shownLanguage, shownList } from './choices/shown';
import { useEditor } from './editor';
import { copyList, listsOf, setSource, sortChoices, usersOf } from './model/choices';
import { addOther, hasOther } from './model/other';
import { valueOf, sheetOf } from './model/sheets';
import { isFileOfChoices, repeatedIn, sourceOf } from './model/source';
import { usePlaces } from './place';
import { useSession } from './session';
import { titleOf } from './titles';
import { c } from './words';

// The choices of the question that is open, edited where people will see them.
const props = defineProps<{ id: number }>();
const editor = useEditor();
const session = useSession();
const places = usePlaces();

const item = computed(() => editor.outline.byId.get(props.id));
const kind = computed(() => (item.value ? sourceOf(item.value) : 'list'));
const list = computed(() => item.value?.list ?? '');
const tableless = computed(() => kind.value === 'file' && !list.value);
const mark = computed(() =>
    item.value?.type === 'rank' ? 'rank' : item.value?.type.startsWith('select_multiple') ? 'many' : 'one',
);
const others = computed(() => usersOf(editor.book, list.value).filter((id) => id !== props.id).length);
const external = computed(() => listsOf(editor.book, 'external_choices').get(list.value)?.choices ?? []);
const externalText = (row: number) => {
    const sheet = sheetOf(editor.book, 'external_choices')!;
    return (
        valueOf(sheet, sheet.rows[row], 'label', shownLanguage(editor)) ||
        valueOf(sheet, sheet.rows[row], 'label')
    );
};
const SOME = 5;

const choosing = ref(false);

const menu = computed((): MenuItem[] => [
    { id: 'source', label: c('source_change'), icon: iconChecklist },
    ...(kind.value === 'list'
        ? [
              { id: 'whole', label: c('open_list'), icon: iconOpenInNew },
              { id: 'sort', label: c('sort_wording'), icon: iconSort, divider: true },
              { id: 'sort_down', label: c('sort_wording_down'), icon: iconSort },
          ]
        : []),
    ...(others.value
        ? [{ id: 'copy', label: c('copy_for_this'), icon: iconContentCopy, divider: true }]
        : []),
]);
function act(id: string) {
    if (id === 'source') choosing.value = true;
    else if (id === 'copy') copy();
    else if (id === 'whole') {
        shownList.value = { list: list.value };
        places.go('choices');
    } else {
        const by = { key: 'label', language: shownLanguage(editor) };
        editor.change((book) => sortChoices(book, list.value, by, id === 'sort_down'));
    }
}
function copy() {
    editor.change((book) => {
        const made = copyList(book, list.value);
        return setSource(made.book, props.id, { list: made.list });
    });
}

const filtered = computed(() => {
    const sheet = sheetOf(editor.book, 'survey');
    return !!item.value && !!valueOf(sheet!, sheet!.rows[item.value.row], 'choice_filter');
});
const canHaveOther = computed(
    () =>
        kind.value === 'list' &&
        mark.value !== 'rank' &&
        !item.value!.other &&
        !hasOther(editor.book, list.value),
);
/** In the languages for which the product has words; whoever translates the form fills in the others. */
function other() {
    editor.change((book) =>
        addOther(book, props.id, (code) => {
            const its = code.split('-')[0];
            if (its === 'bn') return { answer: c('other_bn'), ask: c('other_ask_bn') };
            if (its === 'en') return { answer: c('other_en'), ask: c('other_ask_en') };
            return code ? null : { answer: c('other'), ask: c('other_ask') };
        }),
    );
}

const file = computed(() => session.files.find((x) => x.name === list.value));
function addFile(e: Event) {
    const input = e.target as HTMLInputElement;
    const chosen = input.files?.[0];
    input.value = '';
    // The form asks for the file by the name in the question.
    if (chosen) session.addFiles([new File([chosen], list.value, { type: chosen.type })]);
}
const sign = computed(() => {
    if (kind.value === 'repeat') return iconReplay;
    if (kind.value === 'external') return iconChecklist;
    return file.value?.list ? iconDatabase : iconDescription;
});
const upload = useTemplateRef<HTMLInputElement>('upload');
const repeated = computed(() => editor.outline.byName.get(repeatedIn(list.value))?.[0]);
</script>

<template>
    <section v-if="item" class="ui-stack choices-editor" :aria-label="c('choices')">
        <div class="choices-head">
            <h3 class="ui-label">{{ c('choices') }}</h3>
            <Menu :items="menu" @choose="act">
                <template #trigger="{ props: button }">
                    <Button v-bind="button" kind="text" :trailing="iconExpandMore">{{
                        kind === 'repeat' ? c('source_repeat') : list || c('source')
                    }}</Button>
                </template>
            </Menu>
        </div>

        <template v-if="kind === 'list'">
            <Banner v-if="others" tone="info">
                {{ c('shared', { n: others + 1 }) }}
                <template #actions>
                    <Button kind="text" @click="copy">{{ c('copy_for_this') }}</Button>
                </template>
            </Banner>
            <ChoiceList :list="list" :mark="mark">
                <template #tools>
                    <Button v-if="canHaveOther && !filtered" kind="text" :icon="iconAdd" @click="other">{{
                        c('other_add')
                    }}</Button>
                </template>
            </ChoiceList>
            <div v-if="item.other" class="choices-other">
                <span>{{ c('or_other') }}</span>
                <Button
                    kind="text"
                    @click="editor.change((book) => setSource(book, props.id, { other: false }))"
                    >{{ c('or_other_remove') }}</Button
                >
            </div>
        </template>

        <div v-else class="choices-source">
            <Icon :icon="sign" />
            <div class="ui-stack-s">
                <template v-if="kind === 'file'">
                    <p>{{ tableless ? c('file_none') : c('from_file', { file: list }) }}</p>
                    <p v-if="/\s/.test(list)" class="ui-muted">{{ c('file_with_space') }}</p>
                    <template v-else-if="file">
                        <p class="ui-muted">{{ c(file.list ? 'file_is_list' : 'file_there') }}</p>
                        <FileColumns v-if="!file.list" :key="list" :item="item" :file="file" />
                    </template>
                    <template v-else-if="isFileOfChoices(list)">
                        <p class="ui-muted">{{ c('file_missing') }}</p>
                        <div>
                            <Button :icon="iconUploadFile" @click="upload?.click()">{{
                                c('file_add')
                            }}</Button>
                            <input
                                ref="upload"
                                type="file"
                                accept=".csv,.xml,.geojson"
                                hidden
                                @change="addFile"
                            />
                        </div>
                    </template>
                </template>
                <p v-else-if="kind === 'repeat'">
                    {{
                        repeated
                            ? c('from_repeat', {
                                  question: titleOf(editor.book, repeated, shownLanguage(editor)),
                              })
                            : c('from_repeat_lost', { name: repeatedIn(list) })
                    }}
                </p>
                <template v-else>
                    <p>{{ c('from_external', { n: external.length }) }}</p>
                    <ul class="choices-some">
                        <li v-for="x in external.slice(0, SOME)" :key="x.id" dir="auto">
                            {{ externalText(x.row) || x.name }}
                        </li>
                    </ul>
                </template>
                <div>
                    <!-- One button for both, so that the keyboard is at it again after choosing. -->
                    <Button
                        :kind="tableless ? 'tonal' : 'text'"
                        :class="{ 'c-flush': !tableless }"
                        @click="choosing = true"
                        >{{ c(tableless ? 'file_choose' : 'source_change') }}</Button
                    >
                </div>
            </div>
        </div>

        <Belongs v-if="mark !== 'rank' && !item.other && !tableless" :id="props.id" />
        <ListSource :id="props.id" v-model:open="choosing" />
    </section>
</template>

<style>
.choices-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
}

/* The name of a file has no place where it could break by itself. */
.choices-head > .ui-button,
.choices-source > .ui-stack-s {
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.choices-other {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-8);
}

.choices-source {
    display: flex;
    gap: var(--kds-space-12);
    padding: var(--kds-space-16);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container-low);
}

.choices-source > .ui-icon {
    flex: none;
    color: var(--kds-color-on-surface-variant);
}

.choices-some {
    padding: 0;
    color: var(--kds-color-on-surface-variant);
}
</style>
