<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconAdd,
    iconContentCopy,
    iconContentPaste,
    iconDelete,
    iconEdit,
    iconLanguage,
    iconMoreVert,
    iconTranslate,
} from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import { sayGone } from './choices/shown';
import { useEditor } from './editor';
import LanguageName from './languages/LanguageName.vue';
import TakeTable from './languages/TakeTable.vue';
import WordingTable from './languages/WordingTable.vue';
import {
    type Language,
    languagesOf,
    missingIn,
    removeLanguage,
    renameLanguage,
    setMainLanguage,
    wordingTable,
} from './model/languages';
import { c } from './words';

// The languages of the form, and its wording in all of them.
const editor = useEditor();
const languages = computed(() => languagesOf(editor.book));
const missing = computed(() => missingIn(editor.book));
const several = computed(() => languages.value.length > 1);
const calledBy = (x: Language) => x.title || c('language_none');

const menu = (x: Language, at: number): MenuItem[] => [
    ...(at > 0 && x.name ? [{ id: 'main', label: c('language_make_main'), icon: iconLanguage }] : []),
    // Wording that names no language is often that of one that is there.
    ...(x.name === null
        ? languages.value.flatMap(({ name }) =>
              name
                  ? [
                        {
                            id: `join ${name}`,
                            label: c('language_join', { language: name }),
                            icon: iconTranslate,
                        },
                    ]
                  : [],
          )
        : []),
    { id: 'rename', label: c('language_rename'), icon: iconEdit },
    ...(several.value
        ? [{ id: 'remove', label: c('language_remove'), icon: iconDelete, divider: true, danger: true }]
        : []),
];
const naming = ref(false);
const renaming = ref<{ name: string | null }>();
function name(from?: { name: string | null }) {
    renaming.value = from;
    naming.value = true;
}
function act(id: string, x: Language) {
    if (id === 'main') editor.change((book) => setMainLanguage(book, x.name!));
    else if (id === 'rename') name({ name: x.name });
    else if (id === 'remove') {
        editor.change((book) => removeLanguage(book, x.name));
        sayGone(editor, c('language_removed', { language: calledBy(x) }));
    } else editor.change((book) => renameLanguage(book, null, id.slice('join '.length)));
}

const failed = ref(false);
async function copy() {
    const table = wordingTable(
        editor.book,
        languages.value.map((x) => x.name),
    );
    try {
        await navigator.clipboard.writeText(table);
        failed.value = false;
        showSnack(c('table_copied'));
    } catch {
        failed.value = true;
    }
}
const taking = ref(false);
</script>

<template>
    <div class="ui-stack-l">
        <section class="ui-stack languages" :aria-label="c('languages')">
            <h2 class="ui-title-s">{{ c('languages') }}</h2>
            <Banner v-if="several && languages.some((x) => x.name === null)" tone="warning">{{
                c('language_none_text')
            }}</Banner>
            <ul class="ui-list">
                <ListRow
                    v-for="(x, i) in languages"
                    :key="x.name ?? ''"
                    :title="calledBy(x)"
                    :note="c('missing', { n: missing[i]! })"
                >
                    <template #end>
                        <StatusChip v-if="several && i === 0" tone="info">{{
                            c('language_main')
                        }}</StatusChip>
                        <Menu :items="menu(x, i)" @choose="act($event, x)">
                            <template #trigger="{ props: button }">
                                <IconButton
                                    v-bind="button"
                                    :icon="iconMoreVert"
                                    :label="c('language_more', { language: calledBy(x) })"
                                />
                            </template>
                        </Menu>
                    </template>
                </ListRow>
            </ul>
            <p v-if="several" class="ui-muted">{{ c('language_main_text') }}</p>
            <div>
                <Button kind="tonal" :icon="iconAdd" @click="name()">{{ c('language_add') }}</Button>
            </div>
        </section>
        <template v-if="several">
            <section class="ui-stack languages" :aria-label="c('table')">
                <h2 class="ui-title-s">{{ c('table') }}</h2>
                <p>{{ c('table_text') }}</p>
                <Banner v-if="failed" tone="error">{{ c('table_not_copied') }}</Banner>
                <div class="languages-tools">
                    <Button :icon="iconContentCopy" @click="copy">{{ c('table_copy') }}</Button>
                    <Button :icon="iconContentPaste" @click="taking = true">{{ c('table_take') }}</Button>
                </div>
            </section>
            <WordingTable />
        </template>
        <LanguageName v-model:open="naming" :from="renaming" />
        <TakeTable v-model:open="taking" />
    </div>
</template>

<style>
.languages {
    max-inline-size: 48rem;
}

/* With letters of twice the size the mark and the menu stand below each other on a phone. */
.languages .ui-row-end {
    flex-wrap: wrap;
    justify-content: flex-end;
}

.languages-tools {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8);
}
</style>
