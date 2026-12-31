// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Expression, parseExpression } from '@/engine/xpath';

// The text of a formula in pieces, and as a tree.

export const NAME = String.raw`[\p{L}_][\p{L}\p{N}\p{M}\u200c\u200d_.\-·]*`;
const TOKEN = new RegExp(
    [
        String.raw`(?<text>"[^"]*"|'[^']*')`,
        String.raw`(?<reference>\$\{[^}]*\})`,
        String.raw`(?<number>\d+(?:\.\d*)?|\.\d+)`,
        String.raw`(?<call>${NAME}(?::(?!:)${NAME})?)(?=\s*\()`,
        String.raw`(?<name>${NAME}(?::(?!:)${NAME})?)`,
        String.raw`(?<space>\s+)`,
        String.raw`(?<operator>==|&&|\|\||<>|=>|=<|!(?!=)|%|&|;)`,
        String.raw`(?<sign>!=|<=|>=|\/\/|\.\.|::|[=<>+\-*\/|.,()[\]@])`,
        String.raw`(?<quote>["'])`,
        String.raw`(?<character>.)`,
    ].join('|'),
    'gsu',
);
/** A whole ${name}, also with last-saved# in front. */
export const REFERENCE = new RegExp(`^\\$\\{((?:last-saved#)?${NAME})\\}$`, 'u');
const CURLY: Record<string, string> = { '‘': "'", '’': "'", '“': '"', '”': '"' };

/** With straight quotes instead of those that word processors type, as the converter reads it. */
export const straight = (text: string): string => text.replace(/[‘’“”]/g, (sign) => CURLY[sign]!);

export interface Token {
    kind: string;
    text: string;
    at: number;
}

export interface Scan {
    tokens: readonly Token[];
    /** The names in ${…} by the words that stand for them in what parsed() gives: /word. */
    names: ReadonlyMap<string, string>;
    /** The formula as a tree; null when it cannot be read. */
    parsed(): Expression | null;
}

export function scan(text: string): Scan {
    const plainQuotes = straight(text);
    const tokens = Array.from(plainQuotes.matchAll(TOKEN), (match) => ({
        kind: Object.entries(match.groups!).find(([, part]) => part !== undefined)![0],
        text: match[0],
        at: match.index,
    }));
    // A word that the formula itself does not have.
    let word = 'ref';
    while (plainQuotes.includes(word)) word += 'f';
    const names = new Map<string, string>();
    let whole = tokens.every((token) => token.kind !== 'quote');
    const readable = tokens.map((token) => {
        if (token.kind !== 'reference') return token.text;
        const name = REFERENCE.exec(token.text)?.[1];
        if (!name) whole = false;
        const place = `${word}${names.size}`;
        names.set(place, name ?? '');
        return ` /${place} `;
    });
    return {
        tokens,
        names,
        parsed: () => {
            if (!whole) return null;
            try {
                return parseExpression(readable.join(''));
            } catch {
                return null;
            }
        },
    };
}

/** What stands in brackets, if there are any. */
export const bare = (e: Expression): Expression => (e.kind === 'brackets' ? bare(e.inside) : e);

/** The text of 'a text', and of concat('it', "'", 's'), which is how one with both kinds of quotes is written. */
export function literal(e: Expression): string | null {
    if (e.kind === 'constant') return /^["']/.test(e.text) ? e.text.slice(1, -1) : null;
    if (e.kind !== 'call' || e.name !== 'concat' || !e.args.length) return null;
    const parts = e.args.map(literal);
    return parts.every((part) => part !== null) ? parts.join('') : null;
}
