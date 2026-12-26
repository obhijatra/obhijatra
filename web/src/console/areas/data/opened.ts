// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowReactive, watch } from 'vue';
import { me } from '../../session';
import type { Part } from './filters';
import type { OpenedForm } from './opened/form';

/**
 * The end-to-end encrypted forms whose key file has been opened in this browser, by form. They last
 * while the page is open, through all its parts; a reload forgets them.
 */
export const opened = shallowReactive(new Map<string, OpenedForm>());

/** What somebody looks for in the answers of an opened form. */
export interface Quest {
    search: string;
    parts: Part[];
}

/**
 * These stay here like the key, because an address goes to the server whenever a page is loaded anew,
 * and stays in the history of the browser. The address holds only a number that says which one it is.
 */
const quests = new Map<string, Quest & { form: string }>();
/** Never one that an address from before the page was loaded has. */
let last = Date.now();

export function keepQuest(form: string, quest: Quest): string {
    const number = String(++last);
    quests.set(number, { ...quest, form });
    return number;
}

export function questOf(form: string, number: string): Quest | undefined {
    const quest = quests.get(number);
    return quest?.form === form ? quest : undefined;
}

export function forget(form: string): void {
    opened.get(form)?.close();
    opened.delete(form);
    for (const [number, quest] of quests) if (quest.form === form) quests.delete(number);
}

// The next person at this computer has to bring a key of their own.
watch(
    () => me.value?.id,
    () => [...opened.keys()].forEach(forget),
);
