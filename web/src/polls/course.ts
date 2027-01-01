// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { LiveControl, LiveInteraction, LivePart } from '@/lib/api/types.gen';
import type { Phase, Room } from './room';

// The course of a session: what comes next when a host goes on, on the page or with the space bar.

export interface QuizStep {
    do: 'ask' | 'stop' | 'answer' | 'board' | 'final';
    /** The question, for `ask`. */
    n?: number;
}

export const phaseOf = (i: LiveInteraction): Phase => (i.step?.phase as Phase | undefined) ?? 'wait';

/** The question of a quiz that is on, or the one of a survey that the screen shows. */
export function partOn(i: LiveInteraction): LivePart | undefined {
    const parts = i.content.parts ?? [];
    if (i.kind !== 'quiz') return parts.find((p) => p.id === i.step?.part);
    if (!['ask', 'stop', 'answer'].includes(phaseOf(i))) return undefined;
    // Hosts have all questions, others only the one that is on.
    return parts[Math.min(i.step?.n ?? 1, parts.length) - 1];
}

/** The picture on the screen. */
export function pictureOf(i: LiveInteraction): string | undefined {
    const part = partOn(i);
    return part ? part.picture : i.picture;
}

/** The first question of a quiz that was not asked yet, or 0. */
export function nextQuestion(i: LiveInteraction): number {
    const asked = i.step?.asked ?? [];
    const all = i.step?.of ?? i.content.parts?.length ?? 0;
    for (let n = (i.step?.n ?? 0) + 1; n <= all; n++) if (!asked.includes(n)) return n;
    for (let n = 1; n <= all; n++) if (!asked.includes(n)) return n;
    return 0;
}

/** The next step of a quiz, or null when it is over. */
export function nextStep(i: LiveInteraction): QuizStep | null {
    const next = nextQuestion(i);
    const go: QuizStep = next ? { do: 'ask', n: next } : { do: 'final' };
    switch (phaseOf(i)) {
        case 'wait':
        case 'board':
            return go;
        case 'ask':
            return { do: 'stop' };
        case 'stop':
            return { do: 'answer' };
        case 'answer':
            // The board after the last question is the final result.
            return i.content.board === 'each' && next ? { do: 'board' } : go;
    }
    return null;
}

/** The poll after or before one, among those that are shown one at a time. */
export function beside(all: readonly LiveInteraction[], id: string, by: 1 | -1): LiveInteraction | undefined {
    const row = all.filter((i) => i.kind !== 'questions' || i.id === id);
    const at = row.findIndex((i) => i.id === id);
    if (at < 0) return by > 0 ? row[0] : undefined;
    return row[at + by];
}

/** Something a host does with the session: the fields of a control request that matter for it. */
export type Move = Pick<LiveControl, 'do'> & Partial<LiveControl>;

export const wholeMove = (m: Move): LiveControl => ({
    interaction: '',
    part: '',
    to: '',
    n: 0,
    alone: false,
    text: '',
    minutes: 0,
    ...m,
});

type Now = Pick<Room, 'session' | 'interactions'>;

export const focusOf = (room: Now): LiveInteraction | undefined =>
    room.interactions.find((i) => i.id === room.session?.focus);

/** Brings a poll to the screen: a new one starts, one that was there already is shown again. */
export const goTo = (i: LiveInteraction): Move =>
    i.state === 'draft'
        ? { do: 'start', interaction: i.id, alone: true }
        : { do: 'focus', interaction: i.id };

const isLarge = (i: LiveInteraction) => !!i.step?.large && !!pictureOf(i);

/** What follows the picture on the screen, the next step of the quiz there, or else the next poll. */
export function onward(room: Now): Move | null {
    const at = focusOf(room);
    if (at && isLarge(at) && (at.state === 'live' || at.state === 'locked'))
        return { do: 'reduce', interaction: at.id };
    const step = at?.kind === 'quiz' && at.state === 'live' ? nextStep(at) : null;
    if (step) return { ...step, interaction: at!.id };
    const next = beside(room.interactions, at?.id ?? '', 1);
    return next ? goTo(next) : null;
}

export function toBeside(room: Now, by: 1 | -1): Move | null {
    const next = beside(room.interactions, room.session?.focus ?? '', by);
    return next ? goTo(next) : null;
}

/** Stops the answers to the poll on the screen, or takes them again. */
export function lockOrUnlock(room: Now): Move | null {
    const at = focusOf(room);
    if (!at || (at.state === 'locked' && at.step?.revealed)) return null;
    return { do: at.state === 'live' ? 'lock' : 'unlock', interaction: at.id };
}

/** The picture alone, or beside the rest. */
export function largeOrNot(room: Now): Move | null {
    const at = focusOf(room);
    return at && pictureOf(at) ? { do: isLarge(at) ? 'reduce' : 'enlarge', interaction: at.id } : null;
}

export function showOrHide(room: Now): Move | null {
    const at = focusOf(room);
    return at ? { do: at.results === 'shown' ? 'hide' : 'show', interaction: at.id } : null;
}
