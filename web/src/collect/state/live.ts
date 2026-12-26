// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose } from 'vue';
import type { Topic, Vault } from '@/device';
import { type Async, useAsync } from '@/ui/use/async';
import { vault } from './app';

/** Changes often come in bundles, such as one for every photo of a record. */
const settleMs = 80;

/**
 * Reads something from the open store and reads it again whenever this tab, another one or the server
 * has changed it.
 */
export function useLive<T>(topics: readonly Topic[], read: (vault: Vault) => Promise<T>): Async<T> {
    const store = vault();
    const state = useAsync(() => read(store));
    let timer: ReturnType<typeof setTimeout> | undefined;
    const undo = store.subscribe((changed) => {
        if (!store.unlocked || !changed.some((c) => topics.includes(c))) return;
        clearTimeout(timer);
        timer = setTimeout(() => void state.run(), settleMs);
    });
    onScopeDispose(() => {
        clearTimeout(timer);
        undo();
    });
    return state;
}
