// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, ref, watchEffect } from 'vue';
import { common } from '@/lib/i18n';
import { siteName } from './session';

// The name of the page in the browser's tab, from the most to the least particular:
// "Team – Household survey – Gaibandha field office".

/** Set by the router from a page's `meta.title`. */
export const fromRoute = ref<() => string>(() => '');
const own = ref<(() => string) | null>(null);
const within = ref<(() => string) | null>(null);

function put(place: typeof own, name: () => string): void {
    place.value = name;
    onScopeDispose(() => {
        if (place.value === name) place.value = null;
    });
}

/** For a page whose name is known only once its data is there, for example a person's. */
export const useTitle = (name: () => string): void => put(own, name);

/** For a frame around several pages, for example a project. */
export const useTitleWithin = (name: () => string): void => put(within, name);

export function showTitle(): void {
    watchEffect(() => {
        const page = own.value?.() || fromRoute.value();
        const parts = [page, within.value?.(), siteName.value || common('product_name')];
        document.title = [...new Set(parts.filter(Boolean))].join(' – ');
    });
}
