// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { useRoute, useRouter } from 'vue-router';

/**
 * What a table shows is kept in the address, so that going back from a row finds the same rows, and
 * so that a link can lead to some of them.
 */
export function useQuery() {
    const route = useRoute();
    const router = useRouter();
    return {
        ask: (name: string): string => {
            const value = route.query[name];
            return typeof value === 'string' ? value : '';
        },
        /** Changes some of it; what becomes empty goes from the address. */
        show: (change: Record<string, string>): void => {
            const all = { ...route.query, ...change };
            void router.replace({ query: Object.fromEntries(Object.entries(all).filter(([, v]) => v)) });
        },
    };
}
