// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowRef } from 'vue';

export interface PasswordQuestion {
    /** "confirm": the password was typed too long ago. "session": the person is signed out. */
    why: 'confirm' | 'session';
    answer(yes: boolean): void;
}

/** The question on screen; frame/PasswordPrompt.vue draws it. */
export const question = shallowRef<PasswordQuestion | null>(null);

let open: Promise<boolean> | undefined;

/** Asks for the password. Requests that need it at the same time share one question. */
export function askPassword(why: PasswordQuestion['why']): Promise<boolean> {
    open ??= new Promise((resolve) => {
        question.value = {
            why,
            answer(yes) {
                question.value = null;
                open = undefined;
                resolve(yes);
            },
        };
    });
    return open;
}
