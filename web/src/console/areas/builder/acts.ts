// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, inject, type InjectionKey, reactive, shallowRef, watch } from 'vue';
import { common, formatList } from '@/lib/i18n';
import { matches } from '@/lib/search';
import { closeSnack, showSnack } from '@/ui/snackbar';
import { clipNow, copyClip } from './copying';
import type { Editor } from './editor';
import { keys } from './keys';
import { type Clip, clipOf, pasteClip } from './model/clipboard';
import { besides, holds, type Line, linesOf, placeFor, step, type Way } from './model/moving';
import { usesOf } from './model/names';
import type { Item } from './model/outline';
import {
    addQuestion,
    canMove,
    canWrap,
    duplicateItems,
    moveItems,
    removeItems,
    unwrap,
    wrapItems,
} from './model/questions';
import { type Position, rootsOf } from './model/tree';
import { titleOf } from './titles';
import { typeName } from './typeWords';
import { b } from './words';

// What can be done with the lines of the outline, by keys, by the menu of a line and by dragging.

export interface Acts {
    /** The lines on screen, from the top down. */
    readonly lines: readonly Line[];
    search: string;
    readonly folded: ReadonlySet<number>;
    fold(id: number, folded: boolean): void;
    foldAll(folded: boolean): void;
    /** The selected lines. */
    readonly chosen: ReadonlySet<number>;
    choose(ids: Iterable<number>): void;
    /** Whether a press on a line selects it instead of opening it. */
    choosing: boolean;
    /** The lines that move to where somebody pastes. */
    readonly cut: ReadonlySet<number>;
    /** Forgets what was selected and cut. False when there was nothing. */
    leave(): boolean;
    /** What something is done with that begins at this line: the selected ones, or it alone. */
    about(id: number): number[];
    /** The line that shall have the keyboard. A new object each time. */
    readonly goal: { id: number } | null;
    /** What screen readers are told. */
    readonly said: string;
    say(text: string): void;
    /** The question for a type, below or in this item. */
    adding: { item: Item | undefined; inside: boolean } | null;
    askType(at?: Position | number): void;
    add(type: string): void;
    move(ids: readonly number[], to: Position | null): void;
    step(ids: readonly number[], way: Way): void;
    duplicate(ids: readonly number[]): void;
    remove(ids: readonly number[]): void;
    canWrap(ids: readonly number[]): boolean;
    wrap(ids: readonly number[], kind: 'group' | 'repeat'): void;
    unwrap(id: number): void;
    clip(ids: readonly number[]): Clip;
    copied(ids: readonly number[], cut: boolean): void;
    copy(ids: readonly number[], cut: boolean): void;
    /** Pastes below this line or, without one, at the end. Without a clip it asks the browser for it. */
    paste(at: number | null, clip?: Clip | null): Promise<void>;
    undo(): void;
    redo(): void;
}

const NONE: ReadonlySet<number> = new Set();

/** `open` shows an item and puts the keyboard into its wording. */
export function createActs(editor: Editor, open: (id: number) => void): Acts {
    const folded = shallowRef(NONE);
    const chosen = shallowRef(NONE);
    const cut = shallowRef(NONE);
    const goal = shallowRef<{ id: number } | null>(null);
    const said = shallowRef('');

    const itemOf = (id: number) => editor.outline.byId.get(id);
    const name = (id: number) => titleOf(editor.book, itemOf(id), editor.language);
    const there = (ids: ReadonlySet<number>) =>
        ids.size === 0 || [...ids].every((id) => itemOf(id)) ? ids : new Set([...ids].filter(itemOf));

    const found = computed(() => {
        const text = acts.search;
        if (!text) return undefined;
        const { outline, book, language } = editor;
        return new Set(
            outline.all
                .filter(
                    (item) =>
                        matches(titleOf(book, item, language), text) ||
                        matches(item.name, text) ||
                        matches(typeName(item.type), text),
                )
                .map((item) => item.id),
        );
    });

    /** The way to an item is open. */
    function unfoldTo(id: number | null) {
        const shut = new Set<number>();
        for (let item = id === null ? null : itemOf(id); item; item = item.parent)
            if (folded.value.has(item.id)) shut.add(item.id);
        if (shut.size) folded.value = new Set([...folded.value].filter((x) => !shut.has(x)));
    }
    function goTo(id: number) {
        unfoldTo(itemOf(id)?.parent?.id ?? null);
        goal.value = { id };
    }
    const inside = (item: Item) => holds(item) && !folded.value.has(item.id);
    const placeAt = (id: number | null): Position => {
        const item = id === null ? undefined : itemOf(id);
        return placeFor(editor.outline, item, !!item && inside(item));
    };
    /** Says where something is now. */
    function sayWhere(id: number) {
        const item = itemOf(id);
        if (!item) return;
        const all = besides(editor.outline, item);
        const at = all.indexOf(item) + 1;
        const { parent } = item;
        acts.say(
            parent
                ? b('moved_group', { name: name(id), at, of: all.length, group: name(parent.id) })
                : b('moved_form', { name: name(id), at, of: all.length }),
        );
    }
    /** With a button to undo it, for as long as nothing else is changed. */
    function snack(text: string) {
        const { turn } = editor;
        showSnack(text, { label: common('undo'), run: () => acts.undo() });
        const stop = watch(
            () => editor.turn,
            (now) => {
                stop();
                if (now !== turn) closeSnack();
            },
        );
    }

    const acts: Acts = reactive({
        lines: computed(() => linesOf(editor.outline, folded.value, found.value)),
        search: '',
        folded,
        chosen: computed(() => there(chosen.value)),
        cut: computed(() => there(cut.value)),
        choosing: false,
        goal,
        said,
        adding: null,

        say(text: string) {
            // The same words twice are news only when something is different.
            said.value = said.value === text ? `${text}\u00a0` : text;
        },
        fold(id: number, shut: boolean) {
            const next = new Set(folded.value);
            if (shut) next.add(id);
            else next.delete(id);
            folded.value = next;
        },
        foldAll(shut: boolean) {
            folded.value = new Set(
                shut ? editor.outline.all.filter((item) => item.children.length).map((item) => item.id) : [],
            );
        },
        choose(ids: Iterable<number>) {
            chosen.value = new Set(ids);
        },
        leave() {
            const had = acts.choosing || chosen.value.size > 0 || cut.value.size > 0;
            chosen.value = cut.value = NONE;
            acts.choosing = false;
            return had;
        },
        about: (id: number) => (acts.chosen.has(id) ? [...acts.chosen] : [id]),

        askType(at?: Position | number) {
            const outline = editor.outline;
            if (typeof at !== 'object') {
                const item = itemOf(at ?? editor.open ?? -1);
                acts.adding = { item, inside: !!item && inside(item) };
                return;
            }
            // A place is named by what stands above it.
            const parent = at.parent === null ? undefined : itemOf(at.parent);
            const all = parent?.children ?? outline.items;
            const before = at.before === null ? all.length : all.findIndex((item) => item.id === at.before);
            const above = all[before - 1];
            acts.adding = above ? { item: above, inside: false } : { item: parent, inside: true };
        },
        add(type: string) {
            if (!acts.adding) return;
            const { item, inside } = acts.adding;
            const to = placeFor(editor.outline, item && itemOf(item.id), inside);
            let id = 0;
            editor.change((book) => {
                const added = addQuestion(book, type, to, { language: editor.language });
                id = added.id;
                return added.book;
            });
            acts.adding = null;
            acts.search = '';
            unfoldTo(to.parent);
            open(id);
        },

        move(ids: readonly number[], to: Position | null) {
            const roots = rootsOf(editor.outline, ids);
            const [first] = roots;
            if (!first) return;
            const moving = roots.map((item) => item.id);
            if (!to || !canMove(editor.book, moving, to)) return acts.say(b('move_end'));
            editor.change((book) => moveItems(book, moving, to));
            goTo(first.id);
            sayWhere(first.id);
        },
        step(ids: readonly number[], way: Way) {
            acts.move(ids, step(editor.outline, ids, way, folded.value));
        },
        duplicate(ids: readonly number[]) {
            let copies: number[] = [];
            const roots = rootsOf(editor.outline, ids).map((item) => item.id);
            editor.change((book) => {
                const made = duplicateItems(book, roots);
                copies = made.ids;
                return made.book;
            });
            if (!copies.length) return;
            if (ids.length > 1) chosen.value = new Set(copies);
            goTo(copies[0]!);
            sayWhere(copies[0]!);
        },
        remove(ids: readonly number[]) {
            const { outline } = editor;
            const roots = rootsOf(outline, ids);
            if (!roots.length) return;
            const title = name(roots[0]!.id);
            const all = new Set<Item>();
            const take = (item: Item) => void (all.add(item), item.children.forEach(take));
            roots.forEach(take);
            // What stands next takes the place, else what stood before.
            const last = acts.lines.findLastIndex((line) => all.has(line.item));
            const near =
                acts.lines.slice(last + 1).find((line) => !all.has(line.item)) ??
                acts.lines.slice(0, Math.max(last, 0)).findLast((line) => !all.has(line.item));
            const open = [...all].some((item) => item.id === editor.open);
            editor.change((book) =>
                removeItems(
                    book,
                    roots.map((item) => item.id),
                ),
            );
            chosen.value = NONE;
            acts.choosing = false;
            if (open) editor.open = near?.item.id ?? null;
            if (near) goTo(near.item.id);
            const names = new Set([...all].map((item) => item.name).filter(Boolean));
            const gone = [...names].filter((x) => !editor.outline.byName.has(x));
            const uses = gone.reduce((n, x) => n + usesOf(editor.book, x).length, 0);
            snack(
                all.size === 1 || roots.length === 1
                    ? uses
                        ? b('deleted_used', { name: title, n: uses })
                        : b('deleted', { name: title })
                    : uses
                      ? b('deleted_n_used', { n: all.size, uses })
                      : b('deleted_n', { n: all.size }),
            );
        },
        canWrap: (ids: readonly number[]) =>
            canWrap(
                editor.book,
                rootsOf(editor.outline, ids).map((item) => item.id),
            ),
        wrap(ids: readonly number[], kind: 'group' | 'repeat') {
            let id = 0;
            const roots = rootsOf(editor.outline, ids).map((item) => item.id);
            editor.change((book) => {
                const made = wrapItems(book, roots, kind);
                id = made.id;
                return made.book;
            });
            acts.leave();
            unfoldTo(id);
            open(id);
        },
        unwrap(id: number) {
            const first = itemOf(id)?.children[0]?.id;
            editor.change((book) => unwrap(book, id));
            if (editor.open === id) editor.open = first ?? null;
            if (first !== undefined) goTo(first);
        },

        clip: (ids: readonly number[]) =>
            clipOf(
                editor.book,
                rootsOf(editor.outline, ids).map((item) => item.id),
            ),
        copied(ids: readonly number[], out: boolean) {
            cut.value = out ? new Set(ids) : NONE;
            const roots = rootsOf(editor.outline, ids);
            if (!roots.length) return;
            const n = roots.length;
            showSnack(out ? b('cut_done', { n }) : b('copied', { n, name: name(roots[0]!.id) }));
        },
        copy(ids: readonly number[], out: boolean) {
            copyClip(acts.clip(ids));
            acts.copied(ids, out);
        },
        async paste(at: number | null, given?: Clip | null) {
            const to = placeAt(at);
            // What was cut in this form moves as it is, with its number and everything that names it. Unless the keys
            // bring something else, which was copied since.
            const ids = [...acts.cut];
            if (ids.length && (!given || JSON.stringify(given) === JSON.stringify(acts.clip(ids)))) {
                cut.value = NONE;
                closeSnack();
                return acts.move(ids, to);
            }
            const clip = given === undefined ? await clipNow() : given;
            if (clip === 'closed') return showSnack(b('paste_keys', { keys: keys('ctrl', 'V') }));
            let fresh: number[] = [];
            let left: readonly string[] = [];
            if (clip)
                editor.change((book) => {
                    const pasted = pasteClip(book, clip, to);
                    fresh = pasted.ids;
                    left = pasted.left;
                    return pasted.book;
                });
            if (!fresh.length) return showSnack(b('paste_nothing'));
            acts.search = '';
            unfoldTo(to.parent);
            goTo(fresh[0]!);
            if (fresh.length > 1) chosen.value = new Set(fresh);
            else editor.open = fresh[0]!;
            const what = { n: fresh.length, name: name(fresh[0]!) };
            snack(
                left.length
                    ? b('pasted_left', { ...what, languages: formatList([...left]) })
                    : b('pasted', what),
            );
        },

        undo() {
            if (!editor.canUndo) return;
            editor.undo();
            unfoldTo(editor.item?.parent?.id ?? null);
            acts.say(b('undone'));
        },
        redo() {
            if (!editor.canRedo) return;
            editor.redo();
            unfoldTo(editor.item?.parent?.id ?? null);
            acts.say(b('redone'));
        },
    }) as Acts;
    return acts;
}

export const actsKey: InjectionKey<Acts> = Symbol('acts');

export function useActs(): Acts {
    const acts = inject(actsKey);
    if (!acts) throw new Error('No outline is open');
    return acts;
}
