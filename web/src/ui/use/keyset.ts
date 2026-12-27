// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue';
import { returns } from '@/lib/api/connection';

/** One page of a list that continues from a key ("everything after record X"), not from a number. */
export interface KeysetPage<T> {
    rows: T[];
    /** Where the next page starts; missing or empty on the last page. */
    next?: string | null | undefined;
    /** How many rows match in all, when the server knows. */
    total?: number | undefined;
}

/** What a DataTable shows. A short list that is already complete is just `{ rows }`. */
export interface ListSource<T> {
    readonly rows: readonly T[];
    /** How many rows match in all, when that is known. */
    readonly total?: number | undefined;
    readonly error?: unknown;
    /** The first page is on its way, at the start or because the filter changed. */
    readonly loading?: boolean | undefined;
    readonly loadingMore?: boolean | undefined;
    readonly hasMore?: boolean | undefined;
    /** Adds the next page, or tries again what failed last. */
    more?(): Promise<void>;
    /** Starts again from the first page. */
    reload?(): Promise<void>;
}

export interface Keyset<T> extends Required<ListSource<T>> {
    /** Changes the loaded rows by hand, for example after one was edited. */
    update(change: (rows: readonly T[]) => T[]): void;
}

/**
 * Loads a list page by page, for a DataTable:
 *
 *     const people = useKeyset((after, signal) => fetchPeople({ after, search: search.value, signal }));
 *     watch(search, () => people.reload());
 */
export function useKeyset<T>(
    fetchPage: (after: string | null, signal: AbortSignal) => Promise<KeysetPage<T>>,
    options: { immediate?: boolean } = {},
): Keyset<T> {
    const rows = shallowRef<readonly T[]>([]);
    const total = ref<number>();
    const next = ref<string | null>(null);
    const error = shallowRef<unknown>(null);
    const busy = ref<'no' | 'first' | 'more'>('no');
    let running: AbortController | undefined;
    // The rows on screen may answer an older question than the one asked last: then no page may be
    // added to them before the first page has come.
    let outdated = false;

    async function load(after: string | null): Promise<void> {
        running?.abort();
        const mine = (running = new AbortController());
        busy.value = after === null ? 'first' : 'more';
        if (after === null) outdated = true;
        try {
            const page = await fetchPage(after, mine.signal);
            if (running !== mine) return;
            rows.value = after === null ? page.rows : [...rows.value, ...page.rows];
            next.value = page.next || null;
            if (after === null || page.total !== undefined) total.value = page.total;
            error.value = null;
            outdated = false;
        } catch (e) {
            if (running !== mine) return;
            error.value = e;
        }
        busy.value = 'no';
    }

    onScopeDispose(() => {
        const last = running;
        running = undefined;
        last?.abort();
    });
    if (options.immediate !== false) void load(null);

    const more = async () => {
        if (busy.value !== 'no') return;
        if (outdated) await load(null);
        else if (next.value !== null) await load(next.value);
    };
    watch(returns, () => {
        if (error.value) void more();
    });

    return reactive({
        rows,
        total,
        error,
        loading: computed(() => busy.value === 'first'),
        loadingMore: computed(() => busy.value === 'more'),
        hasMore: computed(() => next.value !== null),
        reload: () => load(null),
        more,
        update: (change: (rows: readonly T[]) => T[]) => {
            rows.value = change(rows.value);
        },
    }) as Keyset<T>;
}
