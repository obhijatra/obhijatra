// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, nextTick, ref, watch } from 'vue';
import { matches } from '@/lib/search';
import { useEditor } from '../editor';
import { tiesOf } from '../model/cascade';
import { addChoice, type Choice, listsOf, moveChoice, removeChoices, wordingOf } from '../model/choices';
import { problemsOfList } from '../model/problems';
import { useSession } from '../session';
import { c } from '../words';
import { useMoving } from './moving';
import { problemText, sayGone, shownLanguage } from './shown';

// What can be done with the rows of a list, wherever they are shown: below each other, or as a table.

export type Step = 'up' | 'down' | 'first' | 'last';

/** Longer lists begin with some of their choices and get a search. */
const LONG = 200;
const PAGE = 50;

/** `box` has the rows as its children, see moving.ts. */
export function useRows(list: () => string, box: () => HTMLElement | null) {
    const editor = useEditor();
    const session = useSession();
    const language = computed(() => shownLanguage(editor));

    const all = computed(() => listsOf(editor.book).get(list())?.choices ?? []);
    const long = computed(() => all.value.length > LONG);
    const places = computed(() => new Map(all.value.map((x, i) => [x.id, i])));
    const placeOf = (id: number) => places.value.get(id) ?? -1;
    const ties = computed(() => tiesOf(editor.book, list()));

    const search = ref('');
    const limit = ref(PAGE);
    const opened = ref<number | null>(null);
    watch(list, () => {
        search.value = '';
        opened.value = null;
    });
    watch([list, search], () => (limit.value = PAGE));
    const every = (row: number) => wordingOf(editor.book, row, 'label');
    const wording = (x: Choice) => wordingOf(editor.book, x.row, 'label', language.value) || every(x.row);
    const found = computed(() =>
        long.value && search.value
            ? all.value.filter((x) => matches(`${x.name}\n${wording(x)}\n${every(x.row)}`, search.value))
            : all.value,
    );
    const shown = computed(() => (long.value ? found.value.slice(0, limit.value) : found.value));

    const problems = computed(() => {
        const texts = new Map<number, string>();
        for (const { problem, spot } of problemsOfList(session.problems, list()))
            if (spot.choice !== undefined && problem.severity !== 'hint' && !texts.has(spot.choice))
                texts.set(spot.choice, problemText(problem));
        return texts;
    });

    const nameOf = (id: number): string => {
        const x = all.value[placeOf(id)];
        return (x && (wording(x) || x.name)) || c('choice_n', { n: placeOf(id) + 1 });
    };

    async function focus(id: number, cell = '') {
        await nextTick();
        const row = box()?.querySelector(`[data-choice="${id}"]`);
        row?.querySelector<HTMLElement>(cell ? `[data-cell="${cell}"]` : 'textarea')?.focus();
    }
    /** Brings a choice onto the screen, wherever it is in a long list, and puts the keyboard into it. */
    function show(id: number, cell?: string) {
        if (!shown.value.some((x) => x.id === id)) search.value = '';
        void nextTick(() => {
            limit.value = Math.max(limit.value, placeOf(id) + 1);
            void focus(id, cell);
        });
    }

    function add(after?: number, cell?: string) {
        let id = 0;
        editor.change((book) => {
            // The next village is mostly one of the same district.
            const like = ties.value.map((x) => x.key);
            const next = addChoice(book, list(), { ...(after !== undefined && { after }), like });
            id = next.id;
            return next.book;
        });
        show(id, cell);
    }
    const isEmpty = (x: Choice) => !x.name && !wording(x) && !wordingOf(editor.book, x.row, 'image');
    /** Enter makes a new choice behind this one, or goes on to the next: two empty ones together help nobody. */
    function addBehind(id: number, cell?: string) {
        const at = placeOf(id);
        const next = all.value[at + 1];
        const isBlank = isEmpty(all.value[at]!);
        if (next && (isBlank || isEmpty(next))) show(next.id, cell);
        else if (!isBlank) add(id, cell);
    }

    function remove(id: number) {
        const name = nameOf(id);
        editor.change((book) => removeChoices(book, [id]));
        sayGone(editor, c('choice_removed', { name }));
    }
    /** Backspace in an empty choice takes it away, but nothing with a picture or a wording in another language. */
    function erase(id: number, cell?: string) {
        const at = shown.value.findIndex((x) => x.id === id);
        const x = shown.value[at]!;
        const beside = shown.value[at - 1] ?? shown.value[at + 1];
        if (!beside || !isEmpty(x)) return;
        editor.change((book) => removeChoices(book, [id]));
        void focus(beside.id, cell);
    }

    const said = ref('');
    function move(id: number, before: number | null) {
        editor.change((book) => moveChoice(book, id, before));
        said.value = c('moved', { name: nameOf(id), n: placeOf(id) + 1, total: all.value.length });
    }
    function step(id: number, to: Step, cell?: string) {
        const at = placeOf(id);
        const ids = all.value.map((x) => x.id);
        if (to === 'up' && at > 0) move(id, ids[at - 1]!);
        else if (to === 'down' && at < ids.length - 1) move(id, ids[at + 2] ?? null);
        else if (to === 'first') move(id, ids[0]!);
        else if (to === 'last') move(id, null);
        void focus(id, cell);
    }
    const { moving, press } = useMoving(box, (id, before) => {
        // At the end of what is on screen, which in a long list is not the end of the list.
        const last = shown.value.at(-1)!;
        move(id, before ?? all.value[placeOf(last.id) + 1]?.id ?? null);
    });

    return {
        all,
        long,
        placeOf,
        ties,
        search,
        found,
        shown,
        more: () => (limit.value += PAGE),
        reach: (n: number) => (limit.value = Math.max(limit.value, n)),
        opened,
        toggle: (id: number) => (opened.value = opened.value === id ? null : id),
        problems,
        nameOf,
        show,
        add,
        addBehind,
        remove,
        erase,
        said,
        step,
        moving,
        press,
    };
}
