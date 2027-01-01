// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { LiveContent } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n/format';
import type { Asked, Value } from './room';
import { w } from './words';

// Whether an answer can be sent, by the rules of the server (internal/live/totals.go), and in words what
// is missing.

/** Letters as the server counts them: an emoji is one. */
export const letters = (text: string): number => [...text].length;

/** Whether a text reads like several in a list: lines with signs or numbers before them, or many lines. */
export function likeAList(text: string): boolean {
    const lines = text.split('\n').filter((l) => l.trim());
    return lines.length > 3 || lines.filter((l) => /^\s*([-–•*·]|[\d০-৯]{1,2}[.)।])\s/.test(l)).length > 1;
}

const line = (text: string | undefined): string => (text ?? '').trim().replace(/\s+/g, ' ');

/** The answer as it is sent, without what is empty. */
export function tidied({ kind, content: c }: Asked, value: Value): Value {
    /** A host may have replaced an option that somebody had chosen, or want no own words any more. */
    const still = (ids: readonly string[] = []) => ids.filter((id) => c.options?.some((o) => o.id === id));
    switch (kind) {
        case 'choice':
        case 'quiz': {
            const other = c.other ? line(value.other) : '';
            return { options: still(value.options), ...(other && { other }) };
        }
        case 'words':
            return { words: (value.words ?? []).map(line).filter(Boolean) };
        case 'rating':
            return { step: value.step ?? 0 };
        case 'ranking':
            return { order: still(value.order) };
        case 'text':
            return { text: (value.text ?? '').trim() };
    }
    return value;
}

export function isEmpty(asked: Asked, value: Value): boolean {
    const v = tidied(asked, value);
    return !(v.options?.length || v.other || v.words?.length || v.step || v.order?.length || v.text);
}

/** How many options somebody may choose, in words; empty where one is chosen. */
export function howMany(c: LiveContent): string {
    const [min, max] = [c.min ?? 1, c.max ?? 1];
    if (max <= 1) return '';
    const all = (c.options?.length ?? 0) + (c.other ? 1 : 0);
    if (min === max) return w('choose_exactly', { n: max });
    if (min > 1) return w('choose_between', { min, max });
    return max >= all ? w('choose_any') : w('choose_up_to', { n: max });
}

/** What is wrong with an answer, or nothing if it can be sent. */
export function problemWith(asked: Asked, value: Value): string | undefined {
    const { kind, content: c } = asked;
    const v = tidied(asked, value);
    switch (kind) {
        case 'choice': {
            const n = (v.options?.length ?? 0) + (v.other ? 1 : 0);
            if (letters(v.other ?? '') > 200) return w('too_long');
            if (n >= (c.min ?? 1) && n <= (c.max ?? 1)) return undefined;
            return howMany(c) || w('choose_one');
        }
        case 'words':
            if (!v.words?.length) return w('word_needed');
            if (v.words.some((x) => letters(x) > (c.length ?? 25))) return w('too_long');
            return undefined;
        case 'rating':
            return v.step ? undefined : w('rating_needed');
        case 'ranking':
            return v.order?.length ? undefined : w('ranking_needed');
        case 'text':
            if (!v.text) return w('text_needed');
            if (letters(v.text) > (c.length ?? 300)) return w('too_long');
            return undefined;
    }
    return undefined;
}

/** The right options in words; empty while they are not told, or where there are none. */
export function solutionOf(c: Pick<LiveContent, 'options'>): string {
    const options = c.options ?? [];
    const right = options.flatMap((o, i) => (o.correct ? [o.text || w('picture_n', { n: i + 1 })] : []));
    return right.length ? w('say_solution', { answer: right.join(', ') }) : '';
}

/** The answer in words, for the person who gave it. */
export function inWords({ kind, content: c }: Asked, value: Value): string[] {
    const name = (id: string) => c.options?.find((o) => o.id === id)?.text ?? '';
    switch (kind) {
        case 'choice':
        case 'quiz':
            return [...(value.options ?? []).map(name), ...(value.other ? [value.other] : [])].filter(
                Boolean,
            );
        case 'words':
            return value.words ?? [];
        case 'rating':
            return value.step ? [w('step_of', { n: value.step, of: c.steps ?? 5 })] : [];
        case 'ranking':
            return (value.order ?? []).map((id, i) => `${formatNumber(i + 1)}. ${name(id)}`);
        case 'text':
            return value.text ? [value.text] : [];
    }
    return [];
}
