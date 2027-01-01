// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey, onScopeDispose } from 'vue';

/** What comes back is called when it has been printed. */
type Whole = () => Promise<() => void>;
const WHOLE: InjectionKey<Set<Whole>> = Symbol('lists to print');

/** The lists of a page that are fetched to their end before it is printed. */
export const wholeKey = WHOLE;

/** Tells the page, if it can be printed as a whole, how to fetch all of a list. */
export function useWhole(fetch: Whole): void {
    const lists = inject(WHOLE, undefined);
    if (!lists) return;
    lists.add(fetch);
    onScopeDispose(() => lists.delete(fetch));
}
