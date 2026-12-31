<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, reactive, ref, useTemplateRef } from 'vue';
import type { Problem } from '@/converter/types';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconChevronRight, iconError, iconLightbulb, iconWarning } from '@/ui/icons/icons';
import { sayGone } from './choices/shown';
import { useEditor } from './editor';
import { idOf, removeRows, sheetOf } from './model/sheets';
import { usePlaces } from './place';
import { type Finding, findings, isAboutLanguages, isShown, placeName, wordsOf } from './problemWords';
import { type Spot, useSession } from './session';
import { s } from './words';

// Everything that was found in the form, mistakes first. A press on one asks the page to show its place.
const emit = defineEmits<{ go: [spot: Spot] }>();
const editor = useEditor();
const session = useSession();
const places = usePlaces();

const ICONS = { error: iconError, warning: iconWarning, hint: iconLightbulb };
const SEVERITIES = ['error', 'warning', 'hint'] as const;
/** So many places of one problem, and so many problems of one kind, are there at first. */
const PLACES = 4;
const PART = 25;
const more = reactive(new Set<Problem>());
const shown = ref(PART);

const groups = computed(() => {
    const all = findings(session.problems);
    return SEVERITIES.map((severity) => ({
        severity,
        all: all.filter(({ problem }) => problem.severity === severity),
    })).filter((group) => group.all.length);
});

function placesOf({ problem, spots }: Finding) {
    const all = [problem.at, ...(problem.also ?? [])];
    const byId = (id: number) => editor.outline.byId.get(id);
    return spots.flatMap((spot, i) => {
        // A question or a line that was deleted since then.
        if (spot.id !== undefined && !byId(spot.id)) return [];
        if (spot.row !== undefined && placeOfRow(spot.row) < 0) return [];
        const name = placeName(editor.book, spot, all[i], editor.language, byId);
        return name ? [{ spot, name }] : [];
    });
}
const placeOfRow = (id: number) =>
    sheetOf(editor.book, 'survey')?.rows.findIndex((row) => idOf(row) === id) ?? -1;
function removeRow(id: number) {
    editor.change((book) => removeRows(book, 'survey', placeOfRow(id)));
    sayGone(editor, s('row_removed'));
}
/** Some places have no field for the file, such as the sound of a choice. It can be chosen right here for all. */
const NO_FILE = ['media_file_missing', 'file_not_saved'];
const input = useTemplateRef<HTMLInputElement>('input');
let wanted = '';
function choose(file: unknown) {
    wanted = String(file);
    input.value!.accept = /\.[^.]+$/.exec(wanted)?.[0] ?? '';
    input.value!.click();
}
function chosen() {
    const file = input.value!.files?.[0];
    input.value!.value = '';
    // The form asks for it by this name.
    if (file) session.addFiles([new File([file], wanted, { type: file.type })]);
}
const entriesOf = (all: readonly Finding[]) =>
    all.slice(0, shown.value).map((one) => ({ ...one, ...wordsOf(one.problem), places: placesOf(one) }));

function go(spot: Spot) {
    if (isAboutLanguages(spot)) {
        emit('go', {});
        places.go('languages');
    } else emit('go', spot);
}
</script>

<template>
    <div class="problems">
        <Banner v-if="session.unchecked" tone="warning" :heading="s('unchecked')">
            <p>{{ session.unchecked }}</p>
            <p>{{ s('unchecked_text') }}</p>
            <template #actions>
                <Button kind="text" :busy="session.checking" @click="session.check()">{{
                    common('try_again')
                }}</Button>
            </template>
        </Banner>
        <p v-else-if="session.checking" class="ui-muted" role="status">{{ s('problems_checking') }}</p>
        <p v-else-if="!groups.length">{{ s('problems_none') }}</p>
        <section v-for="{ severity, all } in groups" :key="severity" :class="`problems-${severity}`">
            <h3 class="ui-title-s">{{ s(`problems_${severity}`) }}</h3>
            <ul>
                <li
                    v-for="{ problem, text, fix, places: where } in entriesOf(all)"
                    :key="problem.code + text + where[0]?.name"
                >
                    <Icon :icon="ICONS[severity]" size="s" />
                    <div>
                        <p class="problems-what">{{ text }}</p>
                        <p v-if="fix" class="ui-muted">{{ fix }}</p>
                        <Button
                            v-if="problem.code === 'media_file_unused'"
                            kind="text"
                            class="c-flush"
                            @click="session.removeFile(String(problem.args['file']))"
                            >{{ s('file_remove') }}</Button
                        >
                        <Button
                            v-if="NO_FILE.includes(problem.code)"
                            kind="text"
                            class="c-flush"
                            @click="choose(problem.args['file'])"
                            >{{ s('file_choose') }}</Button
                        >
                        <Button
                            v-if="problem.code === 'row_skipped' && where[0]"
                            kind="text"
                            class="c-flush"
                            @click="removeRow(where[0].spot.row!)"
                            >{{ s('row_remove') }}</Button
                        >
                        <template
                            v-for="{ spot, name } in where.slice(0, more.has(problem) ? undefined : PLACES)"
                            :key="name"
                        >
                            <button
                                v-if="isShown(spot)"
                                type="button"
                                class="problems-place"
                                @click="go(spot)"
                            >
                                <span>{{ name }}</span><Icon :icon="iconChevronRight" size="s" />
                            </button>
                            <p v-else class="problems-place">{{ name }}</p>
                        </template>
                        <Button
                            v-if="where.length > PLACES && !more.has(problem)"
                            kind="text"
                            class="c-flush"
                            @click="more.add(problem)"
                        >
                            {{ s('places_more', { n: where.length - PLACES }) }}
                        </Button>
                    </div>
                </li>
            </ul>
            <Button v-if="all.length > shown" kind="text" class="c-flush" @click="shown += 4 * PART">
                {{ common('show_more') }}
            </Button>
        </section>
        <input ref="input" type="file" hidden @change="chosen" />
    </div>
</template>

<style>
.problems {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    padding-block-end: var(--kds-space-16);
}

.problems ul {
    margin: 0;
    padding: 0;
    list-style: none;
}

.problems li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-12);
    overflow-wrap: anywhere;
}

.problems li + li {
    border-block-start: 1px solid var(--kds-color-divider);
}

.problems li > .ui-icon {
    margin-block-start: 3px;
    color: var(--kds-color-on-surface-variant);
}

.problems-error li > .ui-icon {
    color: var(--kds-color-error);
}

.problems-warning li > .ui-icon {
    color: var(--kds-color-warning);
}

.problems-what {
    font-weight: var(--kds-weight-strong);
}

.problems-place {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
    inline-size: 100%;
    min-block-size: 44px;
    padding: var(--kds-space-4) 0;
    border: 0;
    background: none;
    color: var(--kds-color-primary);
    font: inherit;
    text-align: start;
}

button.problems-place {
    cursor: pointer;
}

button.problems-place:hover > span {
    text-decoration: underline;
}

p.problems-place {
    min-block-size: 0;
    color: var(--kds-color-on-surface-variant);
}
</style>
