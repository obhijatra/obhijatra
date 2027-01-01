// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey, ref, type Ref, watch } from 'vue';
import { send } from '@/lib/api/client';
import type { AskList } from '@/polls/entries';
import { moveFocusTo } from '@/ui/use/focus';
import type { Joined } from './state';
import type { Ticket } from './ticket';

/** The session that this page is in, for everything on it. */
export interface Here extends Joined {
    /** The time by the server's clock; it moves only while something is timed. */
    readonly time: Readonly<Ref<number>>;
    /** So many must have answered before results are shown. */
    readonly least: Readonly<Ref<number>>;
    /** Nothing more is taken: the session has ended. */
    readonly over: Readonly<Ref<boolean>>;
}

export const HERE: InjectionKey<Here> = Symbol('session');
export const useHere = (): Here => inject(HERE)!;

export const JSON_TYPE = { 'Content-Type': 'application/json' };

/** Asks for what others wrote in an interaction. */
export const itemsOf =
    (ticket: Ticket, interaction: string): AskList =>
    (query, signal) =>
        send('GET', `/live/v1/s/${ticket.session}/items/${interaction}?${query}`, {
            headers: { Authorization: `Live ${ticket.token}` },
            signal,
        });

/** While somebody writes an entry, hosts and the screen see that another one is on its way. */
export function useWriting(ticket: Ticket, interaction: string, text: () => string): void {
    let said = 0;
    watch(text, (now) => {
        if (!now) said = 0;
        if (!now || Date.now() - said < 4_000) return;
        said = Date.now();
        send('POST', `/live/v1/s/${ticket.session}/writing`, {
            headers: { Authorization: `Live ${ticket.token}`, ...JSON_TYPE },
            body: JSON.stringify({ interaction }),
        }).catch(() => {
            // It is not important enough to be tried again.
        });
    });
}

/** After a press that was refused: to the first control with a mistake, where a screen reader reads out why. */
export const toMistake = (form: HTMLElement | null | undefined): Promise<void> =>
    moveFocusTo(() =>
        form?.querySelector<HTMLElement>(
            '.ui-field-wrong :is(input, textarea, select, button):not(:disabled)',
        ),
    );

/** What is written already, and below it what comes back into the same box. */
export const besides = (written: string, back: string): string =>
    written.trim() ? `${written.trimEnd()}\n${back}` : back;

const DRAFTS = 'obhijatra.live-draft.';

/** What somebody has begun to write. It outlasts a reload, and is gone when the tab is closed. */
export function useDraft<T>(session: string, about: string, empty: () => T) {
    const name = `${DRAFTS}${session}.${about}`;
    let first = empty();
    let kept = false;
    try {
        const text = sessionStorage.getItem(name);
        if (text) first = JSON.parse(text) as T;
        kept = !!text;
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
        /** It was there already: the page was loaded again before it was sent. */
        kept,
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
