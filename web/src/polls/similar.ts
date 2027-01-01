// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

const wordsOf = (text: string): string[] => [
    ...new Set(
        text
            .normalize('NFC')
            .toLowerCase()
            .split(/[^\p{L}\p{M}\p{N}]+/u)
            .filter(Boolean),
    ),
];

/** "Road" and "roads", or "রাস্তা" and "রাস্তার": a word with an ending is the same word. */
const same = (a: string, b: string): boolean =>
    a === b || (Math.min(a.length, b.length) > 2 && (a.startsWith(b) || b.startsWith(a)));

/** With fewer letters in common, two texts share only words such as "who" and "for". */
const LEAST = 8;

/** Which part of a text is in another one too, from 0 to 1. Long words say more than short ones. */
export function shared(text: string, other: string): number {
    const words = wordsOf(text);
    const others = wordsOf(other);
    let all = 0;
    let both = 0;
    for (const word of words) {
        all += word.length;
        if (others.some((o) => same(word, o))) both += word.length;
    }
    return words.length > 2 && both >= LEAST ? both / all : 0;
}

/** Those that are most like a text, the closest first; none when nothing is close. */
export function similar<T extends { text: string }>(text: string, all: readonly T[], most = 2): T[] {
    return all
        .map((item) => ({ item, much: shared(text, item.text) }))
        .filter((x) => x.much >= 0.6)
        .sort((a, b) => b.much - a.much)
        .slice(0, most)
        .map((x) => x.item);
}
