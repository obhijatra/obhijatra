// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { onScopeDispose, reactive } from 'vue';

/** How long a second press is still taken for part of the first. */
const SETTLE = 900;

export interface Settle {
    /** Something has just taken another place, so a press now is most likely meant for what stood there before. */
    readonly on: boolean;
    begin(): void;
}

/**
 * For buttons where the next thing takes the place of the last: the steps of a quiz, a list that moves up. Without
 * it, somebody who presses twice also does what comes after, unseen.
 */
export function useSettle(): Settle {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const state = reactive({
        on: false,
        begin() {
            clearTimeout(timer);
            state.on = true;
            timer = setTimeout(() => (state.on = false), SETTLE);
        },
    });
    onScopeDispose(() => clearTimeout(timer));
    return state;
}
