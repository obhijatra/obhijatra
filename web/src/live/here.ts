// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey, ref, type Ref, watch } from 'vue';
import { send } from '@/lib/api/client';
import type { AskList } from '@/polls/entries';
import type { Joined } from './state';
import type { Ticket } from './ticket';

/** The session that this page is in, for everything on it. */
export interface Here extends Joined {
    /** The time by the server's clock; it moves only while something is timed. */
    readonly time: Readonly<Ref<number>>;
    /** Nothing more is taken: the session has ended. */
    readonly over: Readonly<Ref<boolean>>;
}

export const HERE: InjectionKey<Here> = Symbol('session');
export const useHere = (): Here => inject(HERE)!;

/** Asks for what others wrote in an interaction. */
export const itemsOf =
    (ticket: Ticket, interaction: string): AskList =>
    (query, signal) =>
        send('GET', `/live/v1/s/${ticket.session}/items/${interaction}?${query}`, {
            headers: { Authorization: `Live ${ticket.token}` },
            signal,
        });

const DRAFTS = 'obhijatra.live-draft.';

/** What somebody has begun to write. It outlasts a reload, and is gone when the tab is closed. */
export function useDraft<T>(session: string, about: string, empty: () => T) {
    const name = `${DRAFTS}${session}.${about}`;
    let first = empty();
    try {
        const kept = sessionStorage.getItem(name);
        if (kept) first = JSON.parse(kept) as T;
    } catch {
        // Nothing is kept then.
    }
    const value = ref(first) as Ref<T>;
    let quiet = false;
    watch(
        value,
        (v) => {
            try {
                if (quiet) sessionStorage.removeItem(name);
                else sessionStorage.setItem(name, JSON.stringify(v));
            } catch {
                // It then lasts until the page is loaded again.
            }
            quiet = false;
        },
        { deep: true, flush: 'sync' },
    );
    return {
        value,
        clear() {
            quiet = true;
            value.value = empty();
        },
    };
}

export function forgetDrafts(session: string): void {
    try {
        for (const n of Object.keys(sessionStorage))
            if (n.startsWith(`${DRAFTS}${session}.`)) sessionStorage.removeItem(n);
    } catch {
        // There are none.
    }
}
