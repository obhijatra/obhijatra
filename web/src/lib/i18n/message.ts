// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The message format: a small part of ICU MessageFormat, the same part Android's catalogue uses.
//
//   {name}                                   a value; numbers get the language's digits and grouping
//   {n, number}                              the same, said out loud
//   {n, plural, =0 {…} one {…} other {…}}    chosen by the language's plural rules; # is the number
//
// An apostrophe is an ordinary letter unless it stands before a brace or # : '{' is a plain brace.

export type Part =
    string | { name: string } | { name: string; options: Map<string, Part[]> } | { hash: string };

export type Args = Record<string, string | number>;

/** What a language needs to know to fill in a message. */
export interface MessageRules {
    number(n: number): string;
    plural(n: number): Intl.LDMLPluralRule;
}

export class MessageError extends Error {}

const CATEGORY = /^(zero|one|two|few|many|other|=\d+)$/;

export function parse(source: string): Part[] {
    let at = 0;

    const fail = (what: string): never => {
        throw new MessageError(`${what} at ${at} in: ${source}`);
    };
    const space = () => {
        while (/\s/.test(source[at] ?? '')) at++;
    };
    const word = (): string => {
        space();
        const m = /^[=\w]+/.exec(source.slice(at));
        if (!m) return fail('expected a name');
        at += m[0].length;
        space();
        return m[0];
    };
    const expect = (c: string) => {
        if (source[at] !== c) fail(`expected ${c}`);
        at++;
    };

    function text(plural: string | null): Part[] {
        const parts: Part[] = [];
        let run = '';
        const flush = () => {
            if (run) parts.push(run);
            run = '';
        };
        while (at < source.length) {
            const c = source[at]!;
            if (c === "'") {
                const next = source[at + 1];
                if (next === "'") {
                    run += "'";
                    at += 2;
                } else if (next === '{' || next === '}' || (next === '#' && plural)) {
                    const end = source.indexOf("'", at + 1);
                    run += source.slice(at + 1, end < 0 ? undefined : end);
                    at = end < 0 ? source.length : end + 1;
                } else {
                    run += c;
                    at++;
                }
            } else if (c === '{') {
                flush();
                at++;
                parts.push(argument());
            } else if (c === '}') {
                if (plural === null) fail('unexpected }');
                break;
            } else if (c === '#' && plural) {
                flush();
                at++;
                parts.push({ hash: plural });
            } else {
                run += c;
                at++;
            }
        }
        flush();
        return parts;
    }

    function argument(): Part {
        const name = word();
        if (source[at] === '}') {
            at++;
            return { name };
        }
        expect(',');
        const kind = word();
        if (kind === 'number') {
            expect('}');
            return { name };
        }
        if (kind !== 'plural') fail(`${kind} is not supported`);
        expect(',');
        const options = new Map<string, Part[]>();
        space();
        while (source[at] !== '}') {
            const category = word();
            if (!CATEGORY.test(category)) fail(`${category} is not a plural category`);
            expect('{');
            options.set(category, text(name));
            expect('}');
            space();
        }
        at++;
        if (!options.has('other')) fail('a plural needs "other"');
        return { name, options };
    }

    const parts = text(null);
    return parts;
}

/** The names a message fills in, in alphabetical order. */
export function placeholders(parts: Part[], found = new Set<string>()): string[] {
    for (const p of parts) {
        if (typeof p === 'string') continue;
        found.add('name' in p ? p.name : p.hash);
        if ('options' in p) for (const o of p.options.values()) placeholders(o, found);
    }
    return [...found].sort();
}

/** A filled-in message as pieces: text, and the names for which no value was given. */
export function pieces(parts: Part[], args: Args, rules: MessageRules): (string | { name: string })[] {
    const out: (string | { name: string })[] = [];
    const add = (s: string) => {
        const last = out.length - 1;
        if (typeof out[last] === 'string') out[last] += s;
        else out.push(s);
    };
    const value = (name: string) => {
        const v = args[name];
        if (v === undefined) out.push({ name });
        else add(typeof v === 'number' ? rules.number(v) : v);
    };
    for (const p of parts) {
        if (typeof p === 'string') add(p);
        else if ('hash' in p) value(p.hash);
        else if ('options' in p) {
            const n = Number(args[p.name]);
            const chosen =
                p.options.get(`=${n}`) ?? p.options.get(rules.plural(n)) ?? p.options.get('other') ?? [];
            for (const x of pieces(chosen, args, rules)) {
                if (typeof x === 'string') add(x);
                else out.push(x);
            }
        } else value(p.name);
    }
    return out;
}
