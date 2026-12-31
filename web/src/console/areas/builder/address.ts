// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, type ComputedRef, type Ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { shownList } from './choices/shown';
import type { Editor } from './editor';
import type { Part } from './place';
import { isKept } from './titles';

// The address of the builder says which part of it is open, and which question or list: ?part=choices&list=crops, ?q=12.
// On a small screen a question or a list is a page of its own, so that "back" leads to the outline or to the lists.

export const PARTS: readonly Part[] = ['questions', 'choices', 'languages', 'settings'];
export type Shown = Part | 'try';

export interface Address {
    readonly shown: ComputedRef<Shown>;
    /** Whether the open question fills the page. */
    readonly paged: ComputedRef<boolean>;
    to(part: Shown): string;
    go(part: Shown): Promise<unknown>;
    /** From the page of a question back to the outline. */
    leave(): void;
}

export function useAddress(editor: Editor, wide: Readonly<Ref<boolean>>): Address {
    const route = useRoute();
    const router = useRouter();
    const shown = computed((): Shown => {
        const part = route.query['part'];
        return part === 'try' ? part : (PARTS.find((p) => p === part) ?? 'questions');
    });
    /** The place of a question in the form, counted from 1: the number that the page of a question shows as well. */
    const placeOf = (id: number | null) => editor.outline.all.findIndex((item) => item.id === id) + 1 || null;
    const asked = () => Number(route.query['q']) || null;
    const of = (part: Shown, place: number | null = null) => ({
        path: route.path,
        query: {
            // Which version it began with, for as long as there is no draft.
            ...(route.query['version'] && { version: route.query['version'] }),
            ...(part !== 'questions' && { part }),
            ...(place !== null && { q: String(place) }),
        },
    });
    const to = (part: Shown) => router.resolve(of(part)).fullPath;

    // The address follows the page, and the page follows the address when somebody goes back or opens a link.
    let writing = 0;
    watch(
        () => [route.query['q'], shown.value],
        () => {
            if (writing || shown.value !== 'questions') return;
            const id = editor.outline.all[(asked() ?? 0) - 1]?.id;
            if (id !== undefined) editor.open = id;
            else if (!wide.value) editor.open = null;
        },
        { immediate: true, flush: 'sync' },
    );
    watch(
        () => placeOf(editor.open),
        async (place) => {
            if (shown.value !== 'questions' || place === asked()) return;
            // Only the way from the outline to a page is one to go back.
            const page = !wide.value && asked() === null && place !== null;
            writing++;
            await router[page ? 'push' : 'replace'](of('questions', place));
            writing--;
        },
    );
    // Beside the outline there is always a question, as long as the form has one.
    watch(
        () => wide.value && shown.value === 'questions' && editor.open === null,
        (none) => {
            if (none) editor.open = editor.outline.all.find((item) => !isKept(item))?.id ?? null;
        },
        { immediate: true },
    );

    return {
        shown,
        paged: computed(() => !wide.value && shown.value === 'questions' && editor.open !== null),
        to,
        go(part) {
            const { path, query } = of(
                part,
                part === 'questions' && wide.value ? placeOf(editor.open) : null,
            );
            const list = part === 'choices' && shownList.value?.list;
            return router.push({ path, query: { ...query, ...(list && { list }) } });
        },
        leave() {
            const { back } = (history.state ?? {}) as { back?: unknown };
            if (back === to('questions')) router.back();
            else void router.replace(of('questions'));
        },
    };
}
