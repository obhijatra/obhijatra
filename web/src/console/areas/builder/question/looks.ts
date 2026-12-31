// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Look, looksIn, type TypeInfo } from '../model/types';

// The words of the column "appearance" as somebody chooses them: one look, what goes together with it, and the rest.

export interface Looks {
    /** The look; empty for the usual one. */
    main: string;
    /** What it can be combined with. */
    extras: readonly { value: string; on: boolean }[];
    /** Words that nothing here offers, as they are written: "w4", "ex:org.example.scale". */
    others: string;
}

const lower = (word: string) => word.toLowerCase();

export function readLooks(info: TypeInfo, appearance: string): Looks {
    const words = looksIn(appearance);
    const has = new Set(words.map(lower));
    // Of two that go together, the one that goes with fewer others says how the question looks.
    const rank = (look: Look) => (look.also?.length ?? 0) * 1000 + info.looks.indexOf(look);
    const main = info.looks.filter((look) => has.has(look.value)).sort((a, b) => rank(a) - rank(b))[0];
    const extras = info.looks
        .filter((look) => main?.also?.includes(look.value) && rank(look) > rank(main))
        .map(({ value }) => ({ value, on: has.has(value) }));
    const known = new Set([main?.value, ...extras.map((extra) => extra.value)]);
    return {
        main: main?.value ?? '',
        extras,
        others: words.filter((word) => !known.has(lower(word))).join(' '),
    };
}

/** Another look. What was combined with the one before stays when it goes with the new one too. */
export function withLook(info: TypeInfo, appearance: string, to: string): string {
    const { main, extras } = readLooks(info, appearance);
    if (to === main) return appearance;
    const fits = info.looks.find((look) => look.value === to)?.also ?? [];
    const gone = new Set([
        to,
        ...extras.map((extra) => extra.value).filter((extra) => !fits.includes(extra)),
    ]);
    const words = looksIn(appearance).filter((word) => !gone.has(lower(word)));
    const at = words.findIndex((word) => lower(word) === main);
    if (at >= 0) words.splice(at, 1, ...(to ? [to] : []));
    else if (to) words.push(to);
    return words.join(' ');
}

export function withExtra(appearance: string, extra: string, on: boolean): string {
    const words = looksIn(appearance).filter((word) => lower(word) !== extra);
    return [...words, ...(on ? [extra] : [])].join(' ');
}

export function withOtherLooks(info: TypeInfo, appearance: string, others: string): string {
    const before = new Set(looksIn(readLooks(info, appearance).others));
    return [...looksIn(appearance).filter((word) => !before.has(word)), ...looksIn(others)].join(' ');
}
