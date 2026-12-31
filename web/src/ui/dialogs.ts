// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowReactive } from 'vue';

export interface Question {
    title: string;
    /** What will happen, and whether it can be undone. */
    text?: string | undefined;
    /** The verb on the button, "Delete form", never just "OK". */
    confirm: string;
    danger?: boolean | undefined;
    /** The person must type this first: for what cannot be undone and touches much data. */
    type?: string | undefined;
    /**
     * Does the work while the dialog waits. When it fails, the dialog stays open and shows why, and
     * the person can try again.
     */
    work?: (() => Promise<unknown>) | undefined;
}

export interface Asked {
    id: number;
    question: Question;
    answer(yes: boolean): void;
}

/** Questions waiting for an answer; <PageOverlays> shows the first. */
export const asked = shallowReactive<Asked[]>([]);

let count = 0;

/** Asks the person to confirm something. True when they did and `work`, if given, has succeeded. */
export function confirm(question: Question): Promise<boolean> {
    return new Promise((resolve) => {
        const entry: Asked = {
            id: ++count,
            question,
            answer(yes) {
                const at = asked.indexOf(entry);
                if (at >= 0) asked.splice(at, 1);
                resolve(yes);
            },
        };
        asked.push(entry);
    });
}
