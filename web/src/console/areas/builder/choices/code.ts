// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, ref, watch } from 'vue';
import { type Editor, useEditor } from '../editor';
import { changeCode, choiceOf, codeProblem } from '../model/choices';
import type { Left } from '../model/codes';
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
            const { book, left } = changeCode(editor.book, id(), to);
            editor.change(() => book);
            sayLeft(editor, left);
        }
    }
    return { now, text, problem, take };
}

/** Not every formula that goes by a code can follow, and some mean more than before. */
export function sayLeft(editor: Editor, { codes, spots }: Left): void {
    const { book, language, outline } = editor;
    const names = spots.map((spot) =>
        placeName(book, spot, undefined, language, (item) => outline.byId.get(item)),
    );
    if (!names.length) return;
    const places = someOf([...new Set(names)]);
    const [code] = codes;
    sayGone(editor, codes.length > 1 ? c('codes_left', { places }) : c('code_left', { code: code!, places }));
}
