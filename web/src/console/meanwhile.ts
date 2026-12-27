// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, reactive, shallowRef } from 'vue';
import { ApiError } from '@/lib/api/client';
import { composed } from '@/lib/search';

/** One thing that the form shows, for telling what somebody else has changed. */
export interface Part<T> {
    label: string;
    /** How it reads: a text, or several things of which some can be added or removed. */
    of(values: T): string | readonly string[];
}

/** What somebody else has changed in one part. */
export interface Difference {
    label: string;
    now?: string;
    added?: string[];
    removed?: string[];
}

type Fields = Record<string, unknown>;
const isFields = (x: unknown): x is Fields => typeof x === 'object' && x !== null && !Array.isArray(x);

/** The same text for the same values, in whatever order the fields come. */
const text = (value: unknown): string =>
    JSON.stringify(value, (_, x: unknown) =>
        isFields(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => (a < b ? -1 : 1))) : x,
    );
/** What a form shows is watched by the page and cannot be cloned; this is only data. */
const copy = <T>(value: T): T => JSON.parse(JSON.stringify(value)) as T;
/** Values without what the server tidies up before it keeps them: spaces, and how a letter was typed. */
const tidied = <T>(value: T): T =>
    JSON.parse(JSON.stringify(value), (_, x: unknown) =>
        typeof x === 'string' ? composed(x).trim().replace(/\s+/g, ' ') : x,
    ) as T;
const same = (a: unknown, b: unknown): boolean => text(a) === text(b);

/** `now` with what differs between `seen` and `mine`. Where both changed the same, mine stays. */
export function merged<T>(seen: T, mine: T, now: T): T {
    if (same(seen, mine)) return now;
    if (same(seen, now) || !isFields(seen) || !isFields(mine) || !isFields(now)) return mine;
    const names = new Set([...Object.keys(now), ...Object.keys(mine)]);
    const all = [...names].map((n) => [n, merged<unknown>(seen[n], mine[n], now[n])] as const);
    return Object.fromEntries(all.filter(([, value]) => value !== undefined)) as T;
}

/** What differs between `seen` and `now`, except what is the same in `mine`. */
export function differences<T>(parts: readonly Part<T>[], seen: T, mine: T, now: T): Difference[] {
    return parts.flatMap(({ label, of }): Difference[] => {
        const [was, own, is] = [of(seen), of(mine), of(now)];
        if (typeof was === 'string' || typeof own === 'string' || typeof is === 'string')
            return is === was || is === own ? [] : [{ label, now: String(is) }];
        const added = is.filter((x) => !was.includes(x) && !own.includes(x));
        const removed = was.filter((x) => !is.includes(x) && own.includes(x));
        return added.length || removed.length ? [{ label, added, removed }] : [];
    });
}

export interface Whole<H> {
    /** The thing as the form has seen it. */
    readonly seen: H | undefined;
    /** Whether the form holds something that is not saved. */
    readonly dirty: boolean;
    /** Not empty after a refusal: what somebody else changed that the form shows. */
    readonly changes: readonly Difference[];
    /** Shows this and forgets what was typed. */
    take(now: H): void;
    /** Shows this unless something was typed. */
    offer(now: H): void;
    /** Sends what was typed by now. Throws after a refusal of which the person has to know. */
    save(): Promise<H>;
}

/**
 * A form about a thing that is saved as a whole. The server refuses when somebody else has changed it
 * since the form was opened. Then what was typed stays, the form takes over the rest of the present
 * state, and the person sees what is different before they save again. A change that this form does not
 * show stays as it is without a question.
 */
export function useWhole<T extends object, H extends { revision: string }>(o: {
    parts(): readonly Part<T>[];
    values(of: H): T;
    read(): T;
    write(values: T): void;
    fetch(): Promise<H>;
    send(values: T, seen: H): Promise<H>;
}): Whole<H> {
    const seen = shallowRef<H>();
    const changes = shallowRef<Difference[]>([]);
    /** What was sent since. When an answer got lost, the present state can be the person's own try. */
    let tries: T[] = [];

    function take(now: H) {
        seen.value = now;
        tries = [];
        changes.value = [];
        o.write(copy(o.values(now)));
    }

    /** Leaves alone what is on screen already: somebody may be in the middle of a line. */
    function show(values: T) {
        if (!same(o.read(), values)) o.write(copy(values));
    }

    async function save(): Promise<H> {
        changes.value = [];
        for (;;) {
            const before = seen.value!;
            const sent = copy(o.read());
            tries.push(sent);
            try {
                const saved = await o.send(sent, before);
                seen.value = saved;
                tries = [];
                // What was typed since then stays, and is not saved yet.
                show(merged(sent, o.read(), o.values(saved)));
                return saved;
            } catch (e) {
                if (!(e instanceof ApiError && e.code === 'changed_meanwhile')) throw e;
                const now = await o.fetch();
                if (now.revision === before.revision) throw e;
                const [mine, is] = [copy(o.read()), o.values(now)];
                const was = tries.some((t) => same(tidied(t), tidied(is))) ? is : o.values(before);
                seen.value = now;
                tries = [];
                show(merged(was, mine, is));
                changes.value = differences(o.parts(), was, mine, is);
                if (changes.value.length) throw e;
            }
        }
    }

    return reactive({
        seen,
        changes,
        dirty: computed(() => !!seen.value && !same(o.read(), o.values(seen.value))),
        take,
        offer: (now: H) => {
            if (!seen.value || same(o.read(), o.values(seen.value))) take(now);
        },
        save,
    }) as Whole<H>;
}
