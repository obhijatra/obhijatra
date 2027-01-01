// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';
import type { LiveInteraction, LiveSession } from '@/lib/api/types.gen';
import type { Move } from '@/polls/course';
import type { AskList } from '@/polls/entries';
import type { Room } from '@/polls/room';
import type { Settle } from '@/polls/settle';
import type { Tone } from '@/ui/states';
import type { IconShape } from '@/ui/icons/shape';
import { iconCheckCircle, iconEditNote, iconLock, iconPlayCircle, iconSchedule } from '@/ui/icons/icons';
import { h } from './words';

/** The live session whose pages are on screen. */
export interface SessionContext {
    readonly id: string;
    /** What is going on, always up to date. */
    readonly room: Room;
    readonly session: LiveSession;
    /** Whether the signed-in person may lead it, and not only read it. */
    readonly may: boolean;
    /** Whether they may also change what it is made of: its polls and its settings. */
    readonly makes: boolean;
    /** The time by the server's clock. */
    now(): number;
    /** What the server is doing for this page at the moment: the `do` of a move and its poll, or empty. */
    readonly doing: string;
    /** Begins when other buttons have taken the place of those that were pressed, here or on the page of the next poll. */
    readonly settle: Settle;
    /** Does something with the session. True when it was done; otherwise the person was told why not. */
    act(move: Move): Promise<boolean>;
    /** Runs a request about the session, says if it fails, and looks at once what has changed. */
    run(work: () => Promise<unknown>): Promise<boolean>;
    /** Looks at once what has changed, after something was changed here. */
    look(): void;
    /** Asks for the texts, ideas or questions of a poll. */
    list(poll: string): AskList;
    /** The address of a page of the session. */
    at(...parts: string[]): string;
    /** The pages above one of its pages. */
    above(): { label: string; to: string }[];
}

export const sessionKey: InjectionKey<SessionContext> = Symbol('live session');

export function useSession(): SessionContext {
    const context = inject(sessionKey);
    if (!context) throw new Error('This page is not inside a live session');
    return context;
}

interface Look {
    tone: Tone;
    icon: IconShape;
    text: string;
}

/** How the state of a session is shown. */
export function sessionLook(state: string): Look {
    switch (state) {
        case 'open':
            return { tone: 'success', icon: iconPlayCircle, text: h('state_open') };
        case 'soon':
            return { tone: 'info', icon: iconSchedule, text: h('state_soon') };
        case 'ended':
            return { tone: 'neutral', icon: iconCheckCircle, text: h('state_ended') };
    }
    return { tone: 'neutral', icon: iconEditNote, text: h('state_draft') };
}

/** How the state of a poll is shown. */
export function pollLook(poll: LiveInteraction): Look {
    switch (poll.state) {
        case 'live':
            return { tone: 'success', icon: iconPlayCircle, text: h('poll_live') };
        case 'locked':
            return { tone: 'warning', icon: iconLock, text: h('poll_locked') };
        case 'closed':
            return { tone: 'neutral', icon: iconCheckCircle, text: h('poll_closed') };
    }
    return { tone: 'neutral', icon: iconEditNote, text: h('poll_draft') };
}
