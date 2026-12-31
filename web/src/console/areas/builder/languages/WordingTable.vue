<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue';
import { matches } from '@/lib/search';
import Button from '@/ui/Button.vue';
import SearchField from '@/ui/SearchField.vue';
import Select from '@/ui/Select.vue';
import Switch from '@/ui/Switch.vue';
import WordingInput from '../choices/WordingInput.vue';
import { useEditor } from '../editor';
import { setChoice } from '../model/choices';
import { type Language, languagesOf, missingIn, type Wording, wordingsOf } from '../model/languages';
import { sheetOf, valueOf, withValue } from '../model/sheets';
import { useSession } from '../session';
import { c } from '../words';

// All wording of a form in two languages side by side, for somebody who translates it here.
const editor = useEditor();
const session = useSession();

const languages = computed(() => languagesOf(editor.book));
const options = computed(() => languages.value.map((x, i) => ({ value: i, label: calledBy(x) })));
const calledBy = (x: Language) => x.title || c('language_none');
const fromAt = ref(0);
const shownAt = languages.value.findIndex((x) => x.name === editor.language);
const toAt = ref(shownAt > 0 ? shownAt : 1);
watch(languages, (now, before) => {
    // Both stay the same when others go or change places. One that is gone gives its place to the next.
    for (const at of [fromAt, toAt]) {
        const its = now.findIndex((x) => x.name === before[at.value]?.name);
        if (its >= 0) at.value = its;
    }
    if (fromAt.value >= languages.value.length) fromAt.value = 0;
    if (toAt.value >= languages.value.length || toAt.value === fromAt.value)
        toAt.value = fromAt.value ? 0 : 1;
});
const from = computed(() => languages.value[fromAt.value]!);
const to = computed(() => languages.value[toAt.value] ?? from.value);
/** Choosing the same language on both sides means that they change places. */
function choose(side: 'from' | 'to', at: number | undefined) {
    if (at === undefined) return;
    const [mine, other] = side === 'from' ? [fromAt, toAt] : [toAt, fromAt];
    if (other.value === at) other.value = mine.value;
    mine.value = at;
}

const textIn = ({ role, row, key }: Wording, language: string | null): string => {
    const sheet = sheetOf(editor.book, role)!;
    return valueOf(sheet, sheet.rows[row], key, language);
};
const keyOf = (w: Wording) => `${w.id} ${w.key}`;
const all = computed(() => wordingsOf(editor.book));
const left = computed(() => missingIn(editor.book)[toAt.value] ?? 0);

const missing = ref(left.value > 0);
const search = ref('');
const PAGE = 100;
const limit = ref(PAGE);
/** The texts that were found when somebody asked. One that gets its wording now stays where it is. */
const kept = shallowRef<ReadonlySet<string> | null>(null);
watch(
    [missing, search, () => from.value.name, () => to.value.name],
    () => {
        limit.value = PAGE;
        kept.value =
            missing.value || search.value
                ? new Set(
                      all.value
                          .filter((w) => {
                              const [one, two] = [textIn(w, from.value.name), textIn(w, to.value.name)];
                              return !(missing.value && two) && matches(`${one}\n${two}`, search.value);
                          })
                          .map(keyOf),
                  )
                : null;
    },
    { immediate: true },
);
const found = computed(() => (kept.value ? all.value.filter((w) => kept.value!.has(keyOf(w))) : all.value));
const lines = computed(() =>
    found.value.slice(0, limit.value).map((w) => {
        const sheet = sheetOf(editor.book, w.role)!;
        const row = sheet.rows[w.row];
        const its = valueOf(sheet, row, 'name') || valueOf(sheet, row, 'type');
        return {
            w,
            key: keyOf(w),
            kind:
                w.role === 'choices' && w.key === 'label' ? c('text_choice') : c(`text_${w.key as 'label'}`),
            name: w.role === 'choices' ? `${valueOf(sheet, row, 'list_name')} · ${its}` : its,
            from: textIn(w, from.value.name),
            to: textIn(w, to.value.name),
        };
    }),
);

function put({ id, role, row, key }: Wording, text: string) {
    const language = to.value.name;
    editor.change(
        (book) =>
            role === 'choices'
                ? setChoice(book, id, key, text, language, { published: session.published.codes })
                : withValue(book, role, row, key, text, language),
        `${key} ${id} ${language}`,
    );
}

const box = useTemplateRef<HTMLElement>('box');
async function go(at: number) {
    if (at < 0 || at >= found.value.length) return;
    limit.value = Math.max(limit.value, at + 1);
    await nextTick();
    box.value?.querySelectorAll('textarea')[at]?.focus();
}
/** Enter goes to the next text; a new line needs Shift. */
function key(e: KeyboardEvent, at: number) {
    if (e.isComposing || e.key !== 'Enter' || e.shiftKey) return;
    e.preventDefault();
    void go(at + (e.altKey ? -1 : 1));
}
</script>

<template>
    <section class="ui-stack wordings" :aria-label="c('wordings')">
        <h2 class="ui-title-s">{{ c('wordings') }}</h2>
        <div class="wordings-tools">
            <Select
                :model-value="fromAt"
                :label="c('translate_from')"
                :options="options"
                @update:model-value="choose('from', $event)"
            />
            <Select
                :model-value="toAt"
                :label="c('translate_to')"
                :options="options"
                @update:model-value="choose('to', $event)"
            />
            <SearchField v-model="search" :label="c('wordings_search')" />
        </div>
        <Switch v-model="missing" :label="c('only_missing')" />
        <p role="status">{{ c('missing', { n: left }) }}</p>
        <p v-if="!found.length" class="ui-muted">{{ c('wordings_none') }}</p>
        <template v-else>
            <p class="ui-muted ui-caption">{{ c('wordings_keys') }}</p>
            <ul ref="box" class="wordings-lines">
                <li v-for="(x, i) in lines" :key="x.key">
                    <p class="wordings-kind">
                        <span>{{ x.kind }}</span><code translate="no">{{ x.name }}</code>
                    </p>
                    <p class="wordings-from" dir="auto" :lang="from.code || undefined">
                        <template v-if="x.from">{{ x.from }}</template>
                        <span v-else class="ui-muted" :lang="undefined">{{ c('text_missing') }}</span>
                    </p>
                    <WordingInput
                        lines
                        :model-value="x.to"
                        :code="to.code"
                        :label="c('text_in', { language: calledBy(to), text: x.from || x.name })"
                        @update:model-value="put(x.w, $event)"
                        @keydown="key($event, i)"
                    />
                </li>
            </ul>
            <Button v-if="lines.length < found.length" kind="text" @click="limit += PAGE">{{
                c('show_more')
            }}</Button>
        </template>
    </section>
</template>

<style>
.wordings {
    container: wordings / inline-size;
}

.wordings-tools {
    display: grid;
    gap: var(--kds-space-16);
    align-items: end;
}

.wordings-lines > li {
    display: grid;
    gap: var(--kds-space-4) var(--kds-space-24);
    padding-block: var(--kds-space-8);
}

.wordings-kind {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--kds-space-12);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
    overflow-wrap: anywhere;
}

.wordings-from {
    white-space: pre-line;
    overflow-wrap: anywhere;
}

@container wordings (min-width: 40rem) {
    .wordings-tools {
        grid-template-columns: 1fr 1fr;
    }

    .wordings-lines > li {
        grid-template-columns: 1fr 1fr;
        align-items: start;
    }

    .wordings-kind {
        display: flex;
        flex-wrap: wrap;
        gap: 0 var(--kds-space-12);
        grid-column: 1 / -1;
    }

    .wordings-from {
        padding-block: calc((var(--ui-control) - 1.5em) / 2);
    }
}

@container wordings (min-width: 56rem) {
    .wordings-tools {
        grid-template-columns: 1fr 1fr 1fr;
    }
}
</style>
