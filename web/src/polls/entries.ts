// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, reactive, ref, shallowRef, watch } from 'vue';
import type { LiveItem, LiveList } from '@/lib/api/types.gen';

/** Asks for the list of one interaction; the text is what stands after the `?`. */
export type AskList = (query: string, signal: AbortSignal) => Promise<Response>;

export interface Entries {
    readonly items: readonly LiveItem[];
    readonly more: boolean;
    readonly loading: boolean;
    readonly error: unknown;
    /** Goes up with each list that has arrived. */
    readonly round: number;
    next(): Promise<void>;
    reload(): Promise<void>;
    /**
     * Fetches everything there is, however long the list, and goes on doing so until the function that comes back is
     * called: something new may arrive while other lists are still being fetched.
     */
    whole(): Promise<() => void>;
}

/**
 * Keeps a list of texts, ideas or questions up to date while it is on screen. The stream only says that
 * something has changed (`changed` grows); the list itself is fetched, not more often than `every`
 * milliseconds. When `filter` changes, the list starts again.
 */
export function useEntries(
    ask: AskList,
    o: { changed: () => number; filter: () => Record<string, string>; every: number },
): Entries {
    const items = shallowRef<readonly LiveItem[]>([]);
    const next = ref('');
    const loading = ref(false);
    const error = shallowRef<unknown>(null);
    const round = ref(0);
    /** How far somebody has looked: so many pages are kept fresh. */
    let pages = 1;
    let have = -1;
    /** What the stream had said when that list was asked for. */
    let said = -1;
    let fetchedAt = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let running: AbortController | undefined;

    const query = (cursor: string) =>
        new URLSearchParams(Object.entries({ ...o.filter(), cursor }).filter(([, v]) => v !== '')).toString();

    async function fetchAll(): Promise<void> {
        clearTimeout(timer);
        timer = undefined;
        running?.abort();
        const mine = (running = new AbortController());
        loading.value = true;
        const wanted = o.changed();
        try {
            const all: LiveItem[] = [];
            let cursor = '';
            let changed = 0;
            for (let page = 0; page < pages; page++) {
                const list = (await (await ask(query(cursor), mine.signal)).json()) as LiveList;
                if (!page) changed = list.changed;
                all.push(...list.items);
                cursor = list.next ?? '';
                if (!cursor) break;
            }
            if (running !== mine) return;
            // Between two pages an entry can move from one to the other.
            const seen = new Set<string>();
            items.value = all.filter((i) => !i.id || (!seen.has(i.id) && !!seen.add(i.id)));
            next.value = cursor;
            have = Math.max(changed, wanted);
            said = wanted;
            error.value = null;
            round.value++;
        } catch (e) {
            if (running !== mine) return;
            error.value = e;
            // Tried again by itself, as everything on these pages.
            have = -1;
            timer = setTimeout(fetchAll, 5_000);
        }
        fetchedAt = Date.now();
        loading.value = false;
        look();
    }

    function look(): void {
        // After a new start of the server the numbers may be smaller than before.
        const now = o.changed();
        if (timer || (loading.value && running) || (now <= have && now >= said)) return;
        timer = setTimeout(fetchAll, Math.max(0, fetchedAt + o.every - Date.now()));
    }

    watch(o.changed, look);
    watch(
        () => JSON.stringify(o.filter()),
        () => {
            pages = 1;
            have = -1;
            void fetchAll();
        },
        { immediate: true },
    );
    onScopeDispose(() => {
        clearTimeout(timer);
        const last = running;
        running = undefined;
        last?.abort();
    });

    return reactive({
        items,
        loading,
        error,
        round,
        get more() {
            return next.value !== '';
        },
        async next() {
            pages++;
            await fetchAll();
        },
        reload: fetchAll,
        async whole() {
            const before = pages;
            pages = Infinity;
            await fetchAll();
            return () => void (pages = before);
        },
    }) as Entries;
}
