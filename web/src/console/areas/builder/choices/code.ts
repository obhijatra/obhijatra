// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, ref, watch } from 'vue';
import { useEditor } from '../editor';
import { choiceOf, codeProblem, renameChoice } from '../model/choices';
import { c } from '../words';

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
        else if (!problem.value) editor.change((book) => renameChoice(book, id(), to));
    }
    return { now, text, problem, take };
}
