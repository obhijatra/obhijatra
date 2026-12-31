// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, readonly, ref } from 'vue';

const on = ref(false);

/** Whether the page on screen needs the width that the navigation takes. */
export const rail = readonly(on);

/** For a page that is a tool: the navigation shrinks to its icons as long as the page is open. */
export function useRail(): void {
    on.value = true;
    onScopeDispose(() => (on.value = false));
}
