// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type {
    LiveContent,
    LiveCounts,
    LiveInteraction,
    LiveMe,
    LiveNotice,
    LiveOption,
    LivePart,
    LiveSession,
    LiveState,
} from '@/lib/api/types.gen';
import { toLatinDigits } from '@/lib/i18n/format';

// What the pages of a live session know about it (contracts/live-v1.md). The server sends whole objects,
// and the page puts each in the place of the one it has. It never adds anything up.

export const KINDS = [
    'choice',
    'quiz',
    'words',
    'text',
    'rating',
    'ranking',
    'questions',
    'ideas',
    'survey',
] as const;
export type Kind = (typeof KINDS)[number];

/** The kinds that can be a part of a survey. */
export const PART_KINDS = ['choice', 'words', 'text', 'rating', 'ranking'] as const;

export type Phase = 'wait' | 'ask' | 'stop' | 'answer' | 'board' | 'final';

/** What a participant says in an answer: the fields of one kind. */
export interface Value {
    options?: string[];
    other?: string;
    words?: string[];
    step?: number;
    order?: string[];
    text?: string;
    parts?: Record<string, Value>;
}

/** A question to answer: a poll, or one part of a quiz or a survey. */
export interface Asked {
    id: string;
    kind: string;
    title: string;
    content: LiveContent;
}

/** Another one with the same in it, which can be changed without changing the first. */
export const copyOf = <T>(value: T): T => JSON.parse(JSON.stringify(value)) as T;

export const askedPart = (p: LivePart): Asked => ({
    id: p.id,
    kind: p.kind ?? 'choice',
    title: p.title,
    content: p,
});

export interface Room {
    /** The number of the last change this page knows. 0: nothing has arrived yet. */
    rev: number;
    session: LiveSession | null;
    /** In the order that the hosts gave them. */
    interactions: readonly LiveInteraction[];
    notice: LiveNotice | null;
    counts: LiveCounts | null;
    me: LiveMe;
}

export const emptyRoom = (): Room => ({
    rev: 0,
    session: null,
    interactions: [],
    notice: null,
    counts: null,
    me: {},
});

const present = <T extends object>(of: T): Partial<T> =>
    Object.fromEntries(Object.entries(of).filter(([, v]) => v !== undefined && v !== null)) as Partial<T>;

/** The room after news from the server. */
export function merged(room: Room, news: LiveState): Room {
    const before = news.all ? emptyRoom() : room;
    const changed = new Map((news.interactions ?? []).map((i) => [i.id, i]));
    const gone = new Set(news.gone ?? []);
    const kept = before.interactions.filter((i) => !gone.has(i.id) && !changed.has(i.id));
    return {
        rev: news.rev,
        session: news.session ?? before.session,
        interactions:
            changed.size || gone.size || news.all
                ? [...kept, ...changed.values()].sort((a, b) => a.position - b.position)
                : room.interactions,
        notice: news.notice ?? before.notice,
        counts: news.counts ?? before.counts,
        me: news.me ? { ...before.me, ...present(news.me) } : before.me,
    };
}

/** A number for a text, the same on every device. At the end it is stirred, or similar texts stay in order. */
function numberOf(text: string): number {
    let n = 2166136261;
    for (let i = 0; i < text.length; i++) n = Math.imul(n ^ text.charCodeAt(i), 16777619);
    n = Math.imul(n ^ (n >>> 16), 0x85ebca6b);
    n = Math.imul(n ^ (n >>> 13), 0xc2b2ae35);
    return (n ^ (n >>> 16)) >>> 0;
}

/** The options in an order of its own for each participant, which stays the same for them. */
export function shuffled(options: readonly LiveOption[], seed: string): LiveOption[] {
    return options
        .map((o) => ({ o, n: numberOf(`${seed} ${o.id}`) }))
        .sort((a, b) => a.n - b.n)
        .map(({ o }) => o);
}

/** The interaction takes answers. For a quiz its course decides as well. */
export const isOpen = (i: LiveInteraction): boolean => i.state === 'live' && !i.step?.revealed;

/** The order in which the screen shows entries. */
export const screenOrder = (kind: string, content: LiveContent): string =>
    content.sort ?? (kind === 'questions' ? 'liked' : 'new');

export const pictureUrl = (picture: string): string => `/live/v1/pictures/${encodeURIComponent(picture)}`;

/** "482913" is easier to read and to type as "482 913". A code that a host has chosen stays as it is. */
export const spacedCode = (code: string): string => code.replace(/^(\d{3})(\d{3})$/, '$1 $2');

/**
 * An address as people read it from a wall and type it. Without https:// in front browsers may first look at another
 * port, so it is left out only where the server sends them on from there.
 */
export const toType = (address: string, spelled: boolean): string =>
    address.startsWith('https:') && (spelled || new URL(address).port)
        ? address
        : address.replace(/^https?:\/\//, '');

/** What somebody types or scans as a code: capitals, spaces and the script of its digits do not matter. */
export const plainCode = (typed: string): string => toLatinDigits(typed).toLowerCase().replace(/\s+/g, '');
