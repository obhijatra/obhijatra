// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, readonly, ref, type Ref } from 'vue';

/** True while a media query matches, for the few cases where a component must draw something else. */
export function useMediaQuery(query: string): Readonly<Ref<boolean>> {
    const list = matchMedia(query);
    const matches = ref(list.matches);
    const look = () => (matches.value = list.matches);
    list.addEventListener('change', look);
    onScopeDispose(() => list.removeEventListener('change', look));
    return readonly(matches);
}

/** The widths at which page layouts change, in em so that large text counts as a small screen. */
export const PHONE = '(max-width: 37.49em)';
export const RAIL = '(min-width: 52.5em) and (max-width: 74.99em)';
export const WIDE = '(min-width: 75em)';
