// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, inject, type InjectionKey, reactive, shallowRef } from 'vue';
import type { Workbook } from '@/converter/types';
import { type Item, type Outline, outlineOf } from './model/outline';

// The form on screen and what has been done to it. The workbook itself is never changed, see model/sheets.ts.

export interface Editor {
    readonly book: Workbook;
    /** The same with all states to which undoing and redoing can lead. */
    readonly states: readonly Workbook[];
    readonly outline: Outline;
    /** The question or group that is open: its number, see idOf(). */
    open: number | null;
    readonly item: Item | undefined;
    /** The language in which the form is shown: as in its columns, or null for one without a name. */
    language: string | null;
    /** Goes up with every change, also with undoing one. */
    readonly turn: number;
    /**
     * Makes one change, which can be undone as one. Letters typed into the same place, named by `typing`, belong
     * together until somebody has paused or gone elsewhere.
     */
    change(make: (book: Workbook) => Workbook, typing?: string): void;
    undo(): void;
    redo(): void;
    readonly canUndo: boolean;
    readonly canRedo: boolean;
    /** Shows another workbook, such as the one that somebody else has saved, and forgets the steps before. */
    replace(book: Workbook): void;
}

interface Step {
    book: Workbook;
    open: number | null;
}

/** So many steps back. They share nearly everything, so each costs little. */
const STEPS = 200;
/** After such a pause, in ms, typing on is a new step. */
const PAUSE = 1500;

export function createEditor(start: Workbook, now: () => number = Date.now): Editor {
    const book = shallowRef(start);
    const before = shallowRef<readonly Step[]>([]);
    const after = shallowRef<readonly Step[]>([]);
    const turn = shallowRef(0);
    let typed: { place: string; at: number } | null = null;
    const outline = computed(() => outlineOf(book.value));

    const go = (from: typeof before, to: typeof after) => {
        const step = from.value.at(-1);
        if (!step) return;
        typed = null;
        from.value = from.value.slice(0, -1);
        to.value = [...to.value, { book: book.value, open: editor.open }];
        book.value = step.book;
        turn.value++;
        // What the step was about, unless it is gone.
        if (step.open !== null && outline.value.byId.has(step.open)) editor.open = step.open;
        else if (editor.open !== null && !outline.value.byId.has(editor.open)) editor.open = null;
    };

    const editor: Editor = reactive({
        open: null,
        language: null,
        book,
        states: computed(() => [...before.value, { book: book.value }, ...after.value].map((x) => x.book)),
        outline,
        turn,
        item: computed(() => (editor.open === null ? undefined : outline.value.byId.get(editor.open))),
        canUndo: computed(() => before.value.length > 0),
        canRedo: computed(() => after.value.length > 0),
        change(make: (book: Workbook) => Workbook, typing?: string) {
            const next = make(book.value);
            if (next === book.value) return;
            const at = now();
            const same = typing !== undefined && typed?.place === typing && at - typed.at < PAUSE;
            if (!same)
                before.value = [...before.value.slice(1 - STEPS), { book: book.value, open: editor.open }];
            typed = typing === undefined ? null : { place: typing, at };
            after.value = [];
            book.value = next;
            turn.value++;
        },
        undo: () => go(before, after),
        redo: () => go(after, before),
        replace(next: Workbook) {
            typed = null;
            before.value = [];
            after.value = [];
            book.value = next;
            turn.value++;
            if (editor.open !== null && !outline.value.byId.has(editor.open)) editor.open = null;
        },
    }) as Editor;
    return editor;
}

export const editorKey: InjectionKey<Editor> = Symbol('editor');

export function useEditor(): Editor {
    const editor = inject(editorKey);
    if (!editor) throw new Error('No form is open');
    return editor;
}
