// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** How many objects and lists may be inside one another, the outermost one included. */
const maxDepth = 64;

/** The escape for one half of a surrogate pair. */
const halfEscape = /\\u[dD][89a-fA-F]/;
/** Matches only a half that stands alone; two halves in a row are one character to this pattern. */
const lonelyHalf = /\p{Surrogate}/u;

/**
 * Parses text that must be exactly one JSON object in which no name is used twice at any level. Two
 * programs that read a repeated name differently could otherwise be told two different things by one
 * signed message. Half a surrogate pair is refused too: it is not text. Throws a SyntaxError.
 */
export function parseStrictObject(source: string): Record<string, unknown> {
    const value: unknown = JSON.parse(source);
    if (!isObject(value)) throw new SyntaxError('not an object');
    walk(source);
    return value;
}

/** Puts the character for "unreadable" in place of every lonely half of a surrogate pair. */
export const wholeText = (s: string): string => s.replace(/\p{Surrogate}/gu, '\ufffd');

export const isWholeText = (s: string): boolean => !lonelyHalf.test(s);

export function isObject(v: unknown): v is Record<string, unknown> {
    return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** Walks JSON that is already known to be valid, looking at names, brackets and escapes. */
function walk(source: string): void {
    const hasHalves = halfEscape.test(source);
    // One entry per open bracket: the names seen so far, or null for a list.
    const open: (Set<string> | null)[] = [];
    let expectName = false;
    for (let i = 0; i < source.length; i++) {
        switch (source[i]) {
            case '{':
            case '[':
                if (open.length === maxDepth) throw new SyntaxError('nested too deeply');
                open.push(source[i] === '{' ? new Set() : null);
                expectName = source[i] === '{';
                break;
            case '}':
            case ']':
                open.pop();
                expectName = false;
                break;
            case ',':
                expectName = open.at(-1) !== null;
                break;
            case '"': {
                const end = endOfString(source, i);
                const names = open.at(-1);
                const read = () => JSON.parse(source.slice(i, end + 1)) as string;
                if (hasHalves && !isWholeText(read())) throw new SyntaxError('half a character');
                if (expectName && names) {
                    const name = read();
                    if (names.has(name)) throw new SyntaxError('a name is used twice');
                    names.add(name);
                }
                expectName = false;
                i = end;
                break;
            }
        }
    }
}

function endOfString(source: string, start: number): number {
    let i = start + 1;
    while (source[i] !== '"') i += source[i] === '\\' ? 2 : 1;
    return i;
}
