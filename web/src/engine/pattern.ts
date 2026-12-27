// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * The patterns of `regex()` are written for Android, whose rules are not quite those of a browser: `\d`, `\w` and
 * `\s` know every script there, and some things have other names. Here they are put in the browser's words; what
 * cannot be is refused, because a rule that is left out lets every answer through.
 */

const LINE_ENDS = String.raw`\n\x0B\f\r\x85\u2028\u2029`;
const WORD = String.raw`\p{Alphabetic}\p{M}\p{Nd}\p{Pc}\p{Join_Control}`;

/** The start and the end of the whole answer; `^` and `$` can also be those of a line. */
const START = '(?<![^])';
const END = '(?![^])';

/** What stands for a set of characters, as a list that can go within square brackets. */
const SETS: Record<string, string> = {
    d: String.raw`\p{Nd}`,
    w: WORD,
    s: String.raw`\p{White_Space}`,
    h: String.raw`\t\p{Zs}\u180E`,
    v: LINE_ENDS,
};

const SYMBOLS: Record<string, string> = { a: String.raw`\x07`, e: String.raw`\x1B` };

/** Names that Android has for sets which a browser calls something else. */
const PROPERTIES: Record<string, string> = {
    lower: String.raw`\p{Lowercase}`,
    upper: String.raw`\p{Uppercase}`,
    alpha: String.raw`\p{Alphabetic}`,
    digit: String.raw`\p{Nd}`,
    alnum: String.raw`\p{Alphabetic}\p{Nd}`,
    punct: String.raw`\p{P}`,
    punctuation: String.raw`\p{P}`,
    space: String.raw`\p{White_Space}`,
    blank: String.raw`\t\p{Zs}`,
    cntrl: String.raw`\p{Cc}`,
    control: String.raw`\p{Cc}`,
    xdigit: String.raw`\p{Nd}\p{Hex_Digit}`,
    titlecase: String.raw`\p{Lt}`,
    // The only block a form here is likely to name; the browser knows scripts but not blocks.
    inbengali: String.raw`\u0980-\u09FF`,
};

function isKnown(set: string): boolean {
    try {
        return new RegExp(`[${set}]`, 'u').source !== '';
    } catch {
        return false;
    }
}

function propertyOf(name: string): string {
    const bare = name.replace(/^Is/, '');
    const known = PROPERTIES[bare.toLowerCase()];
    if (known !== undefined) return known;
    const found = [`\\p{${bare}}`, `\\p{Script=${bare}}`].find(isKnown);
    if (found === undefined) throw new SyntaxError(`\\p{${name}} is not known`);
    return found;
}

interface Part {
    readonly set: string;
    /** Everything but the set. */
    readonly not: boolean;
}

class PatternReader {
    private at = 0;

    constructor(private readonly text: string) {}

    whole(): string {
        let written = '';
        while (this.at < this.text.length) written += this.next();
        return written;
    }

    private take(pattern: RegExp): RegExpExecArray | null {
        const sticky = new RegExp(pattern, 'uy');
        sticky.lastIndex = this.at;
        const found = sticky.exec(this.text);
        if (found) this.at = sticky.lastIndex;
        return found;
    }

    private next(): string {
        if (this.take(/\[/)) return this.brackets();
        if (this.take(/\]/)) return '\\]';
        if (this.take(/\(\?(?![:=!<])/)) throw new SyntaxError('(?…) does not work here');
        if (this.take(/\\Q/)) return this.quoted();
        if (this.take(/\\b/)) return `(?:(?<=[${WORD}])(?![${WORD}])|(?<![${WORD}])(?=[${WORD}]))`;
        if (this.take(/\\B/)) return `(?:(?<=[${WORD}])(?=[${WORD}])|(?<![${WORD}])(?![${WORD}]))`;
        if (this.take(/\\A/)) return START;
        if (this.take(/\\Z/)) return `(?=\\n?${END})`;
        if (this.take(/\\z/)) return END;
        if (this.take(/\\R/)) return `(?:\\r\\n|[${LINE_ENDS}])`;
        const reference = this.take(/\\(?:[1-9]|k<[A-Za-z][A-Za-z0-9]*>)/);
        if (reference) return reference[0];
        const part = this.part();
        if (part) return `[${part.not ? '^' : ''}${part.set}]`;
        return this.character() ?? this.take(/[^]/)![0];
    }

    private quoted(): string {
        const [, inside = ''] = this.take(/([^]*?)(?:\\E|$)/) ?? [];
        return inside.replace(/[\\^$.*+?()[\]{}|/]/g, '\\$&');
    }

    /** `\d`, `\P{L}` and the like. */
    private part(): Part | null {
        const property = this.take(/\\([pP])(?:([A-Z])|\{(\^?)([^{}]+)\})/);
        if (property) {
            const [, letter, short, turned = '', long = ''] = property;
            return { set: propertyOf(short ?? long), not: (letter === 'P') !== (turned === '^') };
        }
        const [, letter = ''] = this.take(/\\([dDwWsShHvV])/) ?? [];
        const set = SETS[letter.toLowerCase()];
        return set === undefined ? null : { set, not: letter < 'a' };
    }

    /** One character written with a backslash. */
    private character(): string | null {
        const code = this.take(/\\(?:x\{([0-9A-Fa-f]+)\}|0([0-3]?[0-7]{1,2}))/);
        if (code) return `\\u{${code[1] ?? parseInt(code[2]!, 8).toString(16)}}`;
        const same = this.take(/\\(?:x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|c[A-Za-z]|[tnrf])/);
        if (same) return same[0];
        const [, symbol = ''] = this.take(/\\([ae])/) ?? [];
        if (symbol) return SYMBOLS[symbol] ?? '';
        const [, plain] = this.take(/\\([^\p{L}\p{N}])/u) ?? [];
        if (plain !== undefined) return `\\u{${plain.codePointAt(0)!.toString(16)}}`;
        const wrong = this.take(/\\[^]?/u);
        if (wrong) throw new SyntaxError(`${wrong[0]} is not known`);
        return null;
    }

    private brackets(): string {
        const turned = this.take(/\^/) !== null;
        let own = '';
        const others: string[] = [];
        for (let first = true; first || !this.take(/\]/); first = false) {
            if (this.at >= this.text.length) throw new SyntaxError('a [ is not closed');
            if (this.take(/\[|&&/)) throw new SyntaxError('sets within sets do not work');
            const part = this.part();
            if (part?.not) others.push(`[^${part.set}]`);
            else own += part ? part.set : this.inBrackets();
        }
        const all = [...(own ? [`[${own}]`] : []), ...others].join('|');
        if (others.length === 0) return turned ? `[^${own}]` : all;
        return turned ? `(?:(?!${all})[^])` : `(?:${all})`;
    }

    /** One character, or a range of them. A dash that is not between two characters stands for itself. */
    private inBrackets(): string {
        const one = () => this.character() ?? this.take(/[^]/u)![0].replace(/[\]^-]/, '\\$&');
        const from = one();
        const isRange = from !== '\\-' && this.take(/-(?=[^\]])(?!\\[pPdDwWsShHvV])/);
        return isRange ? `${from}-${one()}` : from;
    }
}

/** A pattern as Android reads it, for a whole answer. Throws a SyntaxError for what the browser cannot do. */
export function patternOf(text: string): RegExp {
    const [start = '', begin = '', letters = ''] = /^(\^?)((?:\(\?[A-Za-z]+\))*)/.exec(text) ?? [];
    const flags = new Set(letters.replace(/[()?]/g, ''));
    // On Android these two are always on.
    flags.delete('u');
    flags.delete('U');
    const other = Array.from(flags).find((flag) => !'ims'.includes(flag));
    if (other !== undefined) throw new SyntaxError(`(?${other}) does not work`);
    const pattern = begin + new PatternReader(text.slice(start.length)).whole();
    try {
        return new RegExp(`${START}(?:${pattern})${END}`, `u${Array.from(flags).join('')}`);
    } catch (e) {
        // The browser quotes the pattern as it is written here, which its author would not recognise.
        throw new SyntaxError((e as Error).message.split(': ').at(-1));
    }
}

/** The signs that stand for the dot below a letter: of Hindi, Bangla, Punjabi and Odia. */
const DOTS = Array.from('\u093C\u09BC\u0A3C\u0B3C');

/**
 * Whether a pattern names the dot by itself, as `[ক-হ়া-ৌ]` does, within a range, such as `[অ-ৎ]`, or with all signs
 * that belong to letters, as `[ক-হ\p{M}]` does. Its author thought of ড় as ড with a dot, while an answer keeps it as
 * one letter.
 */
export function namesDot(text: string): boolean {
    if (/\\p(?:M|\{(?:Is|gc=|General_Category=)?(?:Mn?|(?:Nonspacing_)?Mark)\})/.test(text)) return true;
    const written = text.replace(
        /\\(?:u([0-9A-Fa-f]{4})|x\{([0-9A-Fa-f]+)\})/g,
        (_, four?: string, any = '') => String.fromCodePoint(parseInt(four ?? any, 16)),
    );
    const ranges = Array.from(
        written.matchAll(/([^])-([^])/g),
        ([, from = '', to = '']) => [from, to] as const,
    );
    return DOTS.some((dot) => written.includes(dot) || ranges.some(([from, to]) => from <= dot && dot <= to));
}
