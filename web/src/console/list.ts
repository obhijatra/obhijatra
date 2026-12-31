// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, reactive } from 'vue';
import type { Async } from '@/ui/use/async';
import type { ListSource } from '@/ui/use/keyset';

/** Makes the list for a DataTable out of a request that answers with all rows at once. */
export function asList<T, R>(of: Async<T>, rows: (data: T) => readonly R[]): ListSource<R> {
    return reactive({
        rows: computed(() => (of.data === undefined ? [] : rows(of.data))),
        error: computed(() => of.error),
        loading: computed(() => of.loading),
        reload: () => of.run(),
        more: () => of.run(),
    }) as ListSource<R>;
}
