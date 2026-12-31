// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive, shallowReactive } from 'vue';
import { ApiError } from '@/lib/api/client';
import type { LiveItem, LiveMe, LiveMyReply, LiveState } from '@/lib/api/types.gen';
import type { Room, Value } from '@/polls/room';
import type { Event, EventType, Ticket } from './ticket';

/** What the server says became of an event. */
export interface Result {
    id: string;
    result: 'taken' | 'same' | 'old' | 'late' | 'refused';
    code?: string;
    state?: string;
}

/** Where something is that the participant did. */
export type Fate = 'sending' | 'sent' | 'late' | 'refused';

export interface Standing<T> {
    value: T;
    fate: Fate;
    /** Why it was refused. */
    code?: string;
    /** Only the last change was not taken: this value is an earlier one, which counts. */
    counts?: boolean;
}

/** Why the server did not take something. */
export interface Trouble {
    fate: 'late' | 'refused';
    code?: string;
}

const troubleOf = ({ fate, code }: Trouble): Trouble => ({ fate, ...(code && { code }) });

/** One of one's own entries, with where it is. */
export type MyItem = LiveItem & { fate: Fate; code?: string };

/** The same for a reply of one's own. */
export type MyReply = LiveMyReply & { fate: Fate; code?: string };

/** What an event is about. A newer one about the same thing takes the place of one that waits. */
export function subject(e: Pick<Event, 'type' | 'target' | 'part' | 'value'>): string {
    switch (e.type) {
        case 'answer':
        case 'clear':
            return e.part ? `${e.target}/${e.part}` : e.target!;
        case 'item':
        case 'reply':
            return String((e.value as Record<string, unknown>)['item']);
        case 'edit':
        case 'withdraw':
            return e.target!;
        case 'name':
            return 'name';
    }
    return `${e.type} ${e.target}`;
}

const REPLACED: readonly EventType[] = ['answer', 'clear', 'vote', 'react', 'name', 'edit'];
const EDIT_TIME = 5 * 60_000;
const TOO_FAST = 10_500;

export type Post = (events: Event[], signal: AbortSignal) => Promise<{ results: Result[]; rev: number }>;

/**
 * What one participant has done: what the server has, and over it what is still on its way. Every event stays
 * here until the server has said what became of it, also over a reload and a lost connection.
 */
export class Mine {
    /** On its way, in the order in which it was done. */
    readonly waiting: Event[] = shallowReactive([]);
    /** What was not taken, by its subject, until the person does it again. */
    private readonly unhappy = reactive(new Map<string, Trouble & { event: Event }>());
    /** Taken back here. A list that was fetched before may still have it. */
    private readonly removed = shallowReactive(new Set<string>());
    private inFlight = new Set<string>();
    private busy = false;
    private stopped = false;
    private wake: (() => void) | undefined;
    /** What the last requests have changed, for news that was already on its way when they were answered. */
    private own: { rev: number; put: (me: LiveMe) => LiveMe }[] = [];

    constructor(
        private readonly ticket: Ticket,
        private readonly room: Room,
        private readonly post: Post,
        private readonly now: () => number,
        /** The server does not know this participant any more. */
        private readonly joinAgain: () => void,
        /** The server has said what became of an event. */
        private readonly heard: (event: Event, result: Result) => void = () => {},
        /** Sending got no answer: the connection may be gone, also where nothing else has noticed yet. */
        private readonly unheard: () => void = () => {},
    ) {
        this.waiting.push(...ticket.waiting());
    }

    start(): void {
        this.stopped = false;
        this.rest();
        void this.flush();
    }

    stop(): void {
        this.stopped = true;
        // Somebody else may be here next: nothing of this person goes on by itself.
        this.rest();
        this.wake?.();
    }

    /** The connection may be back. */
    nudge(): void {
        this.wake?.();
    }

    do(type: EventType, about: Omit<Event, 'id' | 'seq' | 'type'>): Event {
        const about_ = subject({ type, ...about });
        this.unhappy.delete(about_);
        if (REPLACED.includes(type)) {
            for (const e of this.waiting.filter(
                (x) => !this.inFlight.has(x.id) && REPLACED.includes(x.type) && subject(x) === about_,
            ))
                this.settle(e.id);
        }
        const event = this.ticket.keep({ type, ...about });
        this.waiting.push(event);
        void this.flush();
        return event;
    }

    private settle(id: string): void {
        const at = this.waiting.findIndex((e) => e.id === id);
        if (at >= 0) this.waiting.splice(at, 1);
        this.ticket.done(id);
    }

    private pending(about: string): Event | undefined {
        return this.waiting.findLast((e) => subject(e) === about);
    }

    // ---- What the page shows ----

    /**
     * The answer to a poll or a part of a quiz. Null when there is none. When one was refused it is that one,
     * so that nothing has to be written twice; when a change came too late, the one that counts.
     */
    answer(target: string, part?: string): Standing<Value> | null {
        const about = part ? `${target}/${part}` : target;
        const bad = this.unhappy.get(about);
        const e = this.pending(about);
        if (e) return e.type === 'clear' ? null : { value: e.value as Value, fate: 'sending' };
        const has = this.room.me.answers?.[about]?.value as Value | undefined;
        if (bad) {
            const tried = bad.event.type === 'answer' ? (bad.event.value as Value) : undefined;
            const again = bad.fate === 'refused' && bad.code !== 'answered';
            return {
                value: (again ? (tried ?? has) : (has ?? tried)) ?? {},
                ...troubleOf(bad),
                ...(!again && !!has && { counts: true }),
            };
        }
        return has ? { value: has, fate: 'sent' } : null;
    }

    vote(item: string): number {
        const e = this.pending(`vote ${item}`);
        return e ? Number((e.value as { vote: number }).vote) : (this.room.me.votes?.[item]?.vote ?? 0);
    }

    reaction(item: string): string {
        const e = this.pending(`react ${item}`);
        return e ? (e.value as { reaction: string }).reaction : (this.room.me.votes?.[item]?.reaction ?? '');
    }

    get name(): string {
        const e = this.pending('name');
        return e ? (e.value as { name: string }).name : (this.room.me.name ?? '');
    }

    /** One's own entries in an interaction, newest first, with those that are on their way or were not taken. */
    items(interaction: string): MyItem[] {
        const all: MyItem[] = [];
        for (const i of this.room.me.items ?? []) {
            if (i.interaction !== interaction) continue;
            const e = this.pending(i.id!);
            const bad = this.unhappy.get(i.id!);
            if (e?.type === 'withdraw') continue;
            if (e?.type === 'edit')
                all.push({ ...i, text: (e.value as { text: string }).text, fate: 'sending' });
            else all.push({ ...i, ...(bad ? troubleOf(bad) : { fate: 'sent' }) });
        }
        const add = (e: Event, how: { fate: Fate; code?: string }) => {
            if (e.type !== 'item' || e.target !== interaction) return;
            const { item, ...rest } = this.written(e);
            if (!all.some((i) => i.id === item)) all.push({ ...rest, id: item, interaction, ...how });
        };
        for (const t of this.unhappy.values()) add(t.event, troubleOf(t));
        for (const e of this.waiting) add(e, { fate: 'sending' });
        return all.reverse();
    }

    /** One's own replies to a question, in their order, with those that are on their way or were not taken. */
    replies(to: string): MyReply[] {
        const all: MyReply[] = [];
        for (const r of this.room.me.replies ?? [])
            if (r.to === to && this.pending(r.id)?.type !== 'withdraw') all.push({ ...r, fate: 'sent' });
        const add = (e: Event, how: { fate: Fate; code?: string }) => {
            if (e.type !== 'reply' || e.target !== to) return;
            const { item, ...rest } = this.written(e);
            if (!all.some((r) => r.id === item))
                all.push({ ...rest, id: item, interaction: '', to, state: '', at: Infinity, ...how });
        };
        for (const t of this.unhappy.values()) add(t.event, troubleOf(t));
        for (const e of this.waiting) add(e, { fate: 'sending' });
        return all;
    }

    /** A new entry or reply as others will see it. */
    private written(e: Event) {
        const { named, ...rest } = e.value as unknown as {
            item: string;
            text: string;
            label?: string;
            named?: boolean;
        };
        return { ...rest, ...(named && this.name && { name: this.name }) };
    }

    /** Why the last try to do something was not taken. */
    trouble(about: string): Trouble | undefined {
        return this.unhappy.get(about);
    }

    /** The person has read why, and does not want to see it any more. */
    drop(about: string): void {
        this.unhappy.delete(about);
    }

    /** An entry or a reply that this person has taken back. */
    isRemoved(id: string): boolean {
        return this.removed.has(id) || this.pending(id)?.type === 'withdraw';
    }

    isWaiting(about: string): boolean {
        return !!this.pending(about);
    }

    // ---- What arrives ----

    /**
     * Puts what the server has confirmed since over news that is older than that. Then a slow message cannot
     * take an answer off the screen for a moment.
     */
    over = (room: Room, news: LiveState): Room => {
        // A server that has started again tells everything, and its numbers may be smaller than before.
        this.own = news.all && news.rev < this.room.rev ? [] : this.own.filter((o) => o.rev >= news.rev);
        if (news.me?.answers)
            this.ticket.atLeast(Math.max(0, ...Object.values(news.me.answers).map((a) => a.seq)));
        if (!news.me || !this.own.length) return room;
        return { ...room, me: this.own.reduce((me, o) => o.put(me), room.me) };
    };

    private apply(e: Event, r: Result): (me: LiveMe) => LiveMe {
        const now = this.now();
        const v = (e.value ?? {}) as { text?: string; name?: string };
        const editable = r.state === 'shown' ? { editable_until: now + EDIT_TIME } : {};
        const change = (me: LiveMe, id: string, some: Partial<LiveItem>) => ({
            ...me,
            items: (me.items ?? []).map((i) => (i.id === id ? { ...i, ...some } : i)),
        });
        switch (e.type) {
            case 'answer':
            case 'clear': {
                const at = subject(e);
                return (me) => {
                    const answers = { ...me.answers };
                    if ((answers[at]?.seq ?? 0) > e.seq) return me;
                    if (e.type === 'clear') delete answers[at];
                    else answers[at] = { seq: e.seq, value: e.value };
                    return { ...me, answers };
                };
            }
            case 'vote':
            case 'react':
                return (me) => ({
                    ...me,
                    votes: { ...me.votes, [e.target!]: { ...me.votes?.[e.target!], ...v } },
                });
            case 'name':
                return (me) => ({ ...me, name: v.name ?? '' });
            case 'item': {
                const { item, ...rest } = this.written(e);
                return (me) =>
                    me.items?.some((i) => i.id === item)
                        ? me
                        : {
                              ...me,
                              items: [
                                  ...(me.items ?? []),
                                  {
                                      ...rest,
                                      id: item,
                                      interaction: e.target!,
                                      state: r.state ?? 'shown',
                                      at: now,
                                      ...editable,
                                  },
                              ],
                          };
            }
            case 'reply': {
                const { item, text, name } = this.written(e);
                const made = {
                    id: item,
                    interaction: '',
                    to: e.target!,
                    text,
                    ...(name && { name }),
                    state: r.state ?? 'shown',
                    at: now,
                };
                return (me) =>
                    me.replies?.some((x) => x.id === item)
                        ? me
                        : { ...me, replies: [...(me.replies ?? []), made] };
            }
            case 'edit':
                return (me) =>
                    change(me, e.target!, { text: v.text ?? '', ...(r.state && { state: r.state }) });
            case 'withdraw':
                return (me) => ({
                    ...me,
                    items: (me.items ?? []).filter((i) => i.id !== e.target),
                    replies: (me.replies ?? []).filter((x) => x.id !== e.target),
                });
        }
        return (me) => me;
    }

    private hear(events: readonly Event[], results: readonly Result[], rev: number): void {
        for (const e of events) {
            const r = results.find((x) => x.id === e.id);
            if (!r) continue;
            const about = subject(e);
            if (r.result === 'late' || r.result === 'refused') {
                if (r.code === 'too_fast') {
                    // The server wants a pause between two questions. It goes again by itself, as a new event.
                    const timer = setTimeout(() => {
                        this.held.delete(e.id);
                        this.settle(e.id);
                        this.do(e.type, {
                            ...(e.target && { target: e.target }),
                            ...(e.value && { value: e.value }),
                        });
                    }, TOO_FAST);
                    this.held.set(e.id, timer);
                    continue;
                }
                // A newer one about the same thing is what counts now.
                if (!this.waiting.some((x) => x.seq > e.seq && subject(x) === about))
                    this.unhappy.set(about, { fate: r.result, event: e, ...(r.code && { code: r.code }) });
                this.heard(e, r);
            } else if (r.result !== 'old') {
                const put = this.apply(e, r);
                this.room.me = put(this.room.me);
                if (e.type === 'withdraw') this.removed.add(e.target!);
                this.own.push({ rev, put });
                this.heard(e, r);
            }
            this.settle(e.id);
        }
    }

    /** Refused for now; they go again later. */
    private readonly held = new Map<string, ReturnType<typeof setTimeout>>();

    /** What waits for its turn waits no longer: it goes as it is when this starts again, here or after a reload. */
    private rest(): void {
        for (const timer of this.held.values()) clearTimeout(timer);
        this.held.clear();
    }

    private async flush(): Promise<void> {
        if (this.busy) return;
        this.busy = true;
        let fails = 0;
        /** After a refusal of a whole request they go one by one, to find the one that is wrong. */
        let most = 20;
        while (!this.stopped) {
            const batch = this.waiting.filter((e) => !this.held.has(e.id)).slice(0, most);
            if (!batch.length) break;
            this.inFlight = new Set(batch.map((e) => e.id));
            try {
                const { results, rev } = await this.post(batch, AbortSignal.timeout(20_000));
                this.hear(batch, results, rev);
                fails = 0;
            } catch (e) {
                this.inFlight.clear();
                const status = e instanceof ApiError ? e.status : 0;
                if (status === 401) {
                    this.joinAgain();
                    break;
                }
                if (status >= 400 && status < 500 && status !== 429 && status !== 408) {
                    if (batch.length > 1) most = 1;
                    else
                        this.hear(
                            batch,
                            [{ id: batch[0]!.id, result: 'refused', code: 'value_invalid' }],
                            this.room.rev,
                        );
                    continue;
                }
                if (++fails === 1 && !status) this.unheard();
                await this.pause(Math.min(15_000, 500 * 2 ** fails) * (0.7 + 0.6 * Math.random()));
            }
            this.inFlight.clear();
        }
        this.busy = false;
    }

    private pause(ms: number): Promise<void> {
        return new Promise((resolve) => {
            const timer = setTimeout(done, ms);
            function done() {
                clearTimeout(timer);
                resolve();
            }
            this.wake = done;
        });
    }
}
