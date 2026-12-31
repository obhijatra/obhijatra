// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref, shallowReactive, shallowRef } from 'vue';
import { ApiError, send } from '@/lib/api/client';
import { suggestLocale } from '@/lib/i18n';
import { Follower } from '@/polls/follow';
import { plainCode } from '@/polls/room';
import { w } from '@/polls/words';
import { showSnack } from '@/ui/snackbar';
import { forgetDrafts } from './here';
import { Mine, type Result } from './mine';
import { sessionWith, Ticket, tidyTickets, type Event } from './ticket';
import { whyNot } from './wording';

// Joining a session, and what the page then has of it.

/** What the server tells about a code. */
export interface Found {
    session: string;
    name: string;
    place: string;
    state: 'soon' | 'open' | 'ended';
    opens_at: number;
    closes_at: number;
    passcode: boolean;
    names: 'off' | 'optional' | 'asked' | 'needed';
    language: string;
    keep_days: number;
    /** The clock of the server when it said this. */
    time: number;
}

export type Stage =
    /** Asks for the code. */
    | 'code'
    | 'finding'
    /** The session was found, and nobody has joined it here. */
    | 'join'
    | 'in';

export const live = shallowReactive({
    stage: 'finding' as Stage,
    code: '',
    found: null as Found | null,
    /** Why the last step did not work. */
    problem: null as unknown,
    /** Joining is on its way, or is tried again by itself. */
    busy: false,
    /** The person has just pressed the button for joining. */
    pressed: false,
});

export interface Joined {
    ticket: Ticket;
    follower: Follower;
    mine: Mine;
}
export const joined = shallowRef<Joined | null>(null);
/** The page of the session: polls or questions. */
export const tab = ref<'polls' | 'questions'>('polls');

const JSON_TYPE = { 'Content-Type': 'application/json' };

/** Whether it is worth trying the same again in a moment without asking the person. */
const crowded = (e: unknown): boolean =>
    e instanceof ApiError &&
    // After too many wrong passcodes the same one again only makes it longer.
    e.code !== 'passcode_tries' &&
    (e.status === 429 || e.status >= 500 || e.code === 'session_full');

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms * (0.7 + 0.6 * Math.random())));

let latest = 0;

/** Looks up a code and goes on from there. */
export async function find(typed: string): Promise<void> {
    const code = plainCode(typed);
    const mine = ++latest;
    leaveRoom();
    Object.assign(live, {
        code,
        problem: null,
        busy: true,
        pressed: false,
        found: null,
        stage: 'finding',
    });
    if (!code) {
        Object.assign(live, { stage: 'code', busy: false });
        return;
    }
    for (;;) {
        try {
            const res = await send('GET', `/live/v1/find/${encodeURIComponent(code)}`);
            const found = (await res.json()) as Found;
            if (mine !== latest) return;
            await suggestLocale(found.language);
            if (mine !== latest) return;
            Object.assign(live, { found, busy: false, problem: null });
            if (new Ticket(found.session).token) enter(found.session);
            else live.stage = 'join';
            return;
        } catch (e) {
            if (mine !== latest) return;
            const before = e instanceof ApiError && e.code === 'not_found' && sessionWith(code);
            if (before) {
                enter(before);
                return;
            }
            live.problem = e;
            if (crowded(e)) await wait(3_000);
            else {
                Object.assign(live, { stage: 'code', busy: false });
                return;
            }
            if (mine !== latest) return;
        }
    }
}

/** Asks again for the session on screen, for example whether it has begun. False when nobody answered. */
export async function lookAgain(): Promise<boolean> {
    const { code, stage } = live;
    if (!code || stage !== 'join' || live.busy) return true;
    try {
        const res = await send('GET', `/live/v1/find/${encodeURIComponent(code)}`);
        const found = (await res.json()) as Found;
        // What went wrong before, such as joining too early, is judged anew.
        if (live.stage === 'join' && live.code === code) Object.assign(live, { found, problem: null });
        return true;
    } catch {
        return false;
    }
}

/** Joins the session that was found. What does not work is in `live.problem`. */
export async function join(name: string, passcode: string): Promise<void> {
    const session = live.found?.session;
    if (!session || live.busy) return;
    const mine = latest;
    Object.assign(live, { busy: true, problem: null });
    const ticket = new Ticket(session);
    for (;;) {
        try {
            ticket.token = await tokenFor(ticket, name, passcode);
            if (mine === latest) {
                live.pressed = true;
                enter(session);
            } else live.busy = false;
            return;
        } catch (e) {
            if (mine !== latest) return;
            live.problem = e;
            if (!crowded(e)) {
                live.busy = false;
                return;
            }
            await wait(e instanceof ApiError && e.code === 'session_full' ? 10_000 : 2_500);
            if (mine !== latest) return;
        }
    }
}

async function tokenFor(ticket: Ticket, name: string, passcode: string): Promise<string> {
    const res = await send('POST', `/live/v1/s/${ticket.session}/join`, {
        body: JSON.stringify({ key: ticket.key, name: name.trim(), passcode: passcode.trim() }),
        headers: JSON_TYPE,
    });
    return ((await res.json()) as { token: string }).token;
}

function enter(session: string): void {
    const ticket = new Ticket(session);
    const base = `/live/v1/s/${session}/`;
    const headers = () => ({ Authorization: `Live ${ticket.token}` });
    const over = { me: undefined as Mine | undefined };
    const follower = new Follower(
        (path, signal) => send('GET', base + path, { headers: headers(), signal, cache: 'no-store' }),
        (room, news) => over.me!.over(room, news),
    );
    const mine = new Mine(
        ticket,
        follower.room,
        async (events, signal) => {
            const res = await send('POST', `${base}events`, {
                body: JSON.stringify({ events }),
                headers: { ...headers(), ...JSON_TYPE },
                signal,
            });
            return (await res.json()) as { results: Result[]; rev: number };
        },
        follower.now,
        () => void rejoin(),
        tell,
        () => follower.doubt(),
    );
    over.me = mine;
    joined.value = { ticket, follower, mine };
    Object.assign(live, { stage: 'in', busy: false, problem: null });
    tab.value = 'polls';
    follower.start();
    mine.start();
}

/** Says what the page does not show by itself. */
function tell(event: Event, { result, code, state }: Result): void {
    const taken = result !== 'late' && result !== 'refused';
    if (event.type === 'reply' && taken) showSnack(w(state === 'waiting' ? 'reply_waits' : 'reply_sent'));
    // An answer, an entry, a reply and a name say so where they stand, unless that place has gone too.
    const nowhere = event.type === 'reply' && code === 'gone';
    if (!taken && (nowhere || ['vote', 'react', 'edit', 'withdraw'].includes(event.type)))
        showSnack(result === 'late' ? w('fate_late') : whyNot(code));
}

/** The address keeps up when a host changes the code, so that loading the page again leads back here. */
export function heardCode(code: string): void {
    const plain = plainCode(code);
    joined.value?.ticket.heardCode(plain);
    if (plain === live.code) return;
    live.code = plain;
    history.replaceState(null, '', `/live/#${encodeURIComponent(plain)}`);
}

function leaveRoom(): void {
    joined.value?.follower.stop();
    joined.value?.mine.stop();
    joined.value = null;
}

let rejoinedAt = 0;

/** The server knows the participant no more, for example after it was put back from a backup. */
export async function rejoin(): Promise<void> {
    const at = joined.value;
    if (!at) return;
    const name = at.mine.name;
    leaveRoom();
    live.stage = 'finding';
    // Whoever has left in another tab decides themselves whether to come back as somebody new.
    if (at.ticket.known && Date.now() - rejoinedAt > 60_000) {
        rejoinedAt = Date.now();
        try {
            at.ticket.token = await tokenFor(at.ticket, name, '');
            enter(at.ticket.session);
            return;
        } catch {
            // It needs the passcode or a name: the form asks for them.
        }
    }
    if (at.ticket.known) at.ticket.token = '';
    await find(live.code);
}

/** Forgets the session on this device. What was answered stays in the session. */
function forget(): void {
    const at = joined.value;
    leaveRoom();
    if (!at) return;
    at.ticket.forget();
    forgetDrafts(at.ticket.session);
}

export function leave(): void {
    forget();
    history.pushState(null, '', '/live/');
    void find('');
}

const codeInAddress = () => {
    try {
        return decodeURIComponent(location.hash.slice(1));
    } catch {
        return '';
    }
};

/** How long the page can be out of sight before it stops listening. */
const REST_AFTER = 20_000;

export function start(): void {
    tidyTickets();
    addEventListener('hashchange', () => void find(codeInAddress()));
    addEventListener('popstate', () => {
        if (plainCode(codeInAddress()) !== live.code) void find(codeInAddress());
    });
    const nudge = () => {
        joined.value?.follower.nudge();
        joined.value?.mine.nudge();
        if (live.stage === 'code' && live.problem && live.code) void find(live.code);
    };
    addEventListener('online', nudge);
    // Whoever leaves in one tab has left in all of them, also when the browser's data is deleted.
    addEventListener('storage', () => {
        if (!joined.value || joined.value.ticket.known) return;
        forget();
        void find(live.code);
    });
    let resting: ReturnType<typeof setTimeout> | undefined;
    document.addEventListener('visibilitychange', () => {
        clearTimeout(resting);
        if (document.visibilityState === 'hidden')
            resting = setTimeout(() => joined.value?.follower.stop(), REST_AFTER);
        else {
            joined.value?.follower.start();
            nudge();
        }
    });
    void find(codeInAddress());
}
