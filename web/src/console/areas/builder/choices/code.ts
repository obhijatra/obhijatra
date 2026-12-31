// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, ref, watch } from 'vue';
import { useEditor } from '../editor';
import { choiceOf, codeLeft, codeProblem, renameChoice } from '../model/choices';
import { placeName, someOf } from '../problemWords';
import { c } from '../words';
import { sayGone } from './shown';

/**
 * The code of a choice while somebody writes it. It is taken over when they leave the field: on the way from one
 * code to another it could be that of another choice, and the rules would then mean that one.
 */
export function useCode(id: () => number) {
    const editor = useEditor();
    const now = computed(() => choiceOf(editor.book, id())?.choice.name ?? '');
    const text = ref(now.value);
    watch(now, (code) => (text.value = code));
    const problem = computed(() => {
        if (text.value === now.value) return undefined;
        const why = codeProblem(editor.book, id(), text.value);
        return why ? c(`code_${why}`) : undefined;
    });
    function take() {
        const to = text.value.trim();
        if (to === now.value) text.value = to;
        else if (!problem.value) {
            const { list, choice } = choiceOf(editor.book, id())!;
            editor.change((book) => renameChoice(book, id(), to));
            sayLeft(list.name, choice.name);
        }
    }
    /** Not every formula that has the old code can follow. */
    function sayLeft(list: string, code: string) {
        const { book, language, outline } = editor;
        const names = codeLeft(book, list, code).map((spot) =>
            placeName(book, spot, undefined, language, (item) => outline.byId.get(item)),
        );
        if (names.length) sayGone(editor, c('code_left', { code, places: someOf([...new Set(names)]) }));
    }
    return { now, text, problem, take };
}
