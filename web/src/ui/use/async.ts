// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, reactive, ref, shallowRef, watch } from 'vue';
import { returns } from '@/lib/api/connection';

/** How a request stands. Do not take it apart: `state.data` stays up to date, a copy of it does not. */
export interface Async<T> {
    readonly data: T | undefined;
    readonly error: unknown;
    /** True while a request runs, also when older data is still on screen. */
    readonly loading: boolean;
    /** Starts again and stops the request before it. The old data stays until the new has come. */
    run(): Promise<void>;
    /** Changes the data by hand, for example after saving. */
    set(data: T): void;
}

/**
 * Runs a request for a page or a part of it. The request stops when the component goes away, and an
 * answer that arrives after a newer request has started is dropped.
 *
 *     const project = useAsync((signal) => call('GET /api/v1/projects/{id}', { path: { id }, signal }));
 *
 *     <AsyncView :of="project" v-slot="{ data }"> … </AsyncView>
 */
export function useAsync<T>(
    work: (signal: AbortSignal) => Promise<T>,
    options: { immediate?: boolean } = {},
): Async<T> {
    const data = shallowRef<T>();
    const error = shallowRef<unknown>(null);
    const loading = ref(false);
    let running: AbortController | undefined;

    async function run(): Promise<void> {
        running?.abort();
        const mine = (running = new AbortController());
        loading.value = true;
        try {
            const result = await work(mine.signal);
            if (running !== mine) return;
            data.value = result;
            error.value = null;
        } catch (e) {
            if (running !== mine) return;
            error.value = e;
        }
        loading.value = false;
    }

    onScopeDispose(() => {
        const last = running;
        running = undefined;
        last?.abort();
    });
    if (options.immediate !== false) void run();
    watch(returns, () => {
        if (error.value) void run();
    });

    const set = (value: T) => {
        data.value = value;
        error.value = null;
    };
    return reactive({ data, error, loading, run, set }) as Async<T>;
}
