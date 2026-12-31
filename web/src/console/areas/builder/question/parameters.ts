// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Single settings of the column "parameters", which reads "start=1 end=5; step=1". The converter takes spaces, commas
// and semicolons between them, also around the equals sign.

interface Pair {
    name: string;
    value: string;
    from: number;
    to: number;
}

const PAIR = /([^\s=,;]+)[\s,;]*=[\s,;]*([^\s=,;]+)/g;

const pairsIn = (text: string): Pair[] =>
    [...text.matchAll(PAIR)].map((found) => ({
        name: found[1]!.toLowerCase(),
        value: found[2]!,
        from: found.index,
        to: found.index + found[0].length,
    }));

/** The value of one of them; when it is there twice the last one counts. */
export const parameterOf = (text: string, name: string): string =>
    pairsIn(text).findLast((pair) => pair.name === name)?.value ?? '';

/** Takes pieces out of a text, each with what separates it from its neighbours. */
function without(text: string, pieces: readonly Pair[]): string {
    return [...pieces]
        .reverse()
        .reduce((rest, { from, to }) => {
            const before = rest.slice(0, from).replace(/[\s,;]+$/, '');
            const after = rest.slice(to);
            return before ? before + after : after.replace(/^[\s,;]+/, '');
        }, text)
        .trim();
}

/** The text with another value for one of them; everything else stays as it is written. An empty one goes. */
export function withParameter(text: string, name: string, value: string): string {
    const clean = value.replace(/[\s=,;]+/g, '');
    const pairs = pairsIn(text).filter((pair) => pair.name === name);
    if (!clean) return pairs.length ? without(text, pairs) : text;
    const last = pairs.at(-1);
    if (!last) return [text.trim(), `${name}=${clean}`].filter(Boolean).join(' ');
    return last.value === clean
        ? text
        : text.slice(0, last.to - last.value.length) + clean + text.slice(last.to);
}

/** What the text says besides these names, as it is written. */
export const otherParameters = (text: string, known: readonly string[]): string =>
    without(
        text,
        pairsIn(text).filter((pair) => known.includes(pair.name)),
    );

export function withOtherParameters(text: string, known: readonly string[], others: string): string {
    const mine = pairsIn(text).filter((pair) => known.includes(pair.name));
    return [...mine.map(({ name, value }) => `${name}=${value}`), others.trim()].filter(Boolean).join(' ');
}
