// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { patternOf } from './pattern';
import {
    mapExpression,
    parseExpression,
    plainPath,
    quote,
    relativePath,
    resolvePath,
    writeExpression,
    type Expression,
} from './xpath';

/** What the ODK engine evaluates. Any other function name in a form would leave its field empty without a word. */
const KNOWN = new Set(
    `abs acos area asin atan atan2 base64-decode boolean boolean-from-string ceiling checklist coalesce concat
    contains cos count count-non-empty count-selected current date date-time decimal-date-time decimal-time digest
    distance ends-with exp exp10 false floor format-date format-date-time geofence id if indexed-repeat instance int
    jr:choice-name jr:itext join lang last local-name log log10 max min name namespace-uri normalize-space not now
    number once pi position pow pulldata random randomize regex round selected selected-at sin sqrt starts-with
    string string-length substr substring substring-after substring-before sum tan today translate true uuid
    weighted-checklist`.split(/\s+/),
);

/** Written into forms here, after what they ask for is checked: a form itself cannot use it. */
export const FROM_QUESTION = 'from-question';

const YES_OR_NO = new Set(
    `boolean boolean-from-string checklist contains ends-with false geofence lang not regex selected starts-with
    true weighted-checklist`.split(/\s+/),
);

/**
 * A number moved up by less than it can be told apart by. The engine rounds 1.005 to 1.00, because the computer
 * holds it as slightly less, and -2.5 to -3. ODK Collect gives 1.01 and -2, and so must the browser.
 */
function halfUp(x: string): string {
    return `(${x}) + if(abs(${x}) < 1000000000000, abs(${x}) * 0.0000000000000004, 0)`;
}

export interface FieldFacts {
    readonly content: 'text' | 'number' | 'calculated' | 'yes-no';
    /** Its type in the form: `date`, `int` and so on. */
    readonly type: string;
}

/** What the rules of one form have to be read with. */
export interface FormFacts {
    /** Paths of every repeat. */
    readonly repeats: ReadonlySet<string>;
    /** By the path of every field. */
    readonly fields: ReadonlyMap<string, FieldFacts>;
    /** The root's `version`, for `version()`. */
    readonly version: string;
}

/**
 * What a rule is for: it says yes or no, it is written into its field, or people see what it gives, on the form
 * or in the words of a choice.
 */
export type Purpose = 'decides' | 'fills' | 'shows' | 'names';

/** Whether an expression says yes or no, rather than giving a number or a text. */
function isYesOrNo(e: Expression): boolean {
    if (e.kind === 'brackets') return isYesOrNo(e.inside);
    if (e.kind === 'binary') return !['+', '-', '*', 'div', 'mod', '|'].includes(e.operator);
    return e.kind === 'call' && YES_OR_NO.has(e.name);
}

/** Whether a function gives this argument on as it is. */
function givesOn(name: string, at: number): boolean {
    return name === 'coalesce' || name === 'once' || (name === 'if' && at > 0);
}

/** Whether an expression can say yes or no, perhaps in one branch of `if()` only. */
export function canSayYesOrNo(e: Expression): boolean {
    if (e.kind === 'brackets') return canSayYesOrNo(e.inside);
    if (isYesOrNo(e)) return true;
    return e.kind === 'call' && e.args.some((a, at) => givesOn(e.name, at) && canSayYesOrNo(a));
}

/** Yes and no as ODK Collect writes them into a record; the engine would write `true` and `false`. */
function asWritten(e: Expression): Expression {
    if (e.kind === 'brackets') return { ...e, inside: asWritten(e.inside) };
    if (isYesOrNo(e)) return call('if', e, constant('1'), constant('0'));
    if (e.kind !== 'call') return e;
    return { ...e, args: e.args.map((a, at) => (givesOn(e.name, at) ? asWritten(a) : a)) };
}

const constant = (text: string): Expression => ({ kind: 'constant', text });
const call = (name: string, ...args: Expression[]): Expression => ({ kind: 'call', name, args });

/**
 * ODK's help adds days with `date(decimal-date-time(x) + 30)`. East of Greenwich that is a day too early in ODK
 * Collect, because the day there begins before the one in Greenwich. The calendar here is what is meant.
 */
function dateFrom(e: Expression): Expression {
    const inside = mapExpression(e, (part) =>
        part.kind === 'call' && part.name === 'decimal-date-time' ? { ...part, name: 'number' } : part,
    );
    return call('date', inside);
}

/** What makes the right text of a result, by the type of the field it goes into: `today() + 7` is a date there. */
const INTO: Record<string, (e: Expression) => Expression> = {
    date: dateFrom,
    dateTime: (e) => call('date-time', e),
    time: (e) => call('format-date-time', e, constant("'%H:%M:%S'")),
};

const CONDITIONAL: Record<string, string> = {
    'count-if': 'count',
    'sum-if': 'sum',
    'min-if': 'min',
    'max-if': 'max',
};

/** Where a part of a rule stands. `at` is the form's field that `.` means there; null within other lists. */
interface Place {
    readonly at: string | null;
    readonly inPredicate: boolean;
}

/**
 * Puts the rules about one field of a form in words that the browser engine knows, with the meaning they have in
 * ODK Collect, by which forms are written and tried out. This is the only place where the words of a rule change;
 * how the engine makes numbers, dates and patterns of values is set in library.ts. Four things differ here:
 *
 * - names of some functions;
 * - `/data/person/age`, written within an entry of `person`, is that same entry's age in Collect. For the engine
 *   it is the age of everyone, so it is written here as `../age`. The same holds for a path that is given as a
 *   text, to `jr:choice-name()`;
 * - a field on its own as a yes-or-no question is "yes" in Collect when something is in it. For the engine it is
 *   "yes" whenever the field exists, even when it is empty or holds 0;
 * - what a rule writes into a field takes the form that a record has there: 1 for yes, a date for a number of days.
 */
export class RuleWriter {
    constructor(
        private readonly facts: FormFacts,
        private readonly ref: string,
    ) {}

    rewrite(text: string, purpose: Purpose): string {
        const standard = mapExpression(parseExpression(text), (e) =>
            e.kind === 'call' ? (this.standard(e.name, e.args) ?? e) : e,
        );
        const read = this.read(standard, purpose === 'decides', { at: this.ref, inPredicate: false });
        return writeExpression(purpose === 'fills' ? this.filling(read) : read);
    }

    /**
     * A choice stands in a list and not in an entry of a repeat. What its words show of an entry is looked up from
     * the question that offers it, with a function of library.ts.
     */
    fromQuestion(text: string): string {
        const inEntry = (path: string) => sharedRepeat(path, path, this.facts.repeats) !== null;
        const looked = mapExpression(parseExpression(text), (part) => {
            const path = plainPath(part);
            return path !== null && inEntry(path) ? call(FROM_QUESTION, constant(quote(path))) : part;
        });
        return writeExpression(looked);
    }

    private filling(e: Expression): Expression {
        const written = asWritten(e);
        return INTO[this.facts.fields.get(this.ref)?.type ?? '']?.(written) ?? written;
    }

    // ---- Functions with other names ----

    /**
     * Says in standard XPath what some forms ask for with other function names. Only those with one clear meaning
     * are here; conformance/web-gaps.md lists the rest, which are refused when the form is opened.
     */
    private standard(name: string, args: readonly Expression[]): Expression | null {
        if (name === 'date' && args[0]) return dateFrom(args[0]);
        const written = this.standardText(name, args);
        return written === null ? null : parseExpression(written);
    }

    private standardText(name: string, args: readonly Expression[]): string | null {
        const [a = '', b = '', c = ''] = args.map(writeExpression);
        const plain = CONDITIONAL[name];
        if (plain !== undefined && args.length === 2) return `${plain}(${this.filtered(args[0], args[1])})`;
        switch (`${name}/${args.length}`) {
            case 'join-if/3':
                return `join(${a}, ${this.filtered(args[1], args[2])})`;
            case 'index/0':
                return this.index();
            case 'version/0':
                return quote(this.facts.version);
            case 'linebreak/0':
                return "'\n'";
            case 'empty/1':
                return `(string-length(${a}) = 0)`;
            case 'is-selected/2':
                return `selected(${a}, ${b})`;
            case 'enclosed-area/1':
                return `area(${a})`;
            case 'distance-between/2':
                return `distance(${a}, ${b})`;
            case 'choice-label/2':
                return `jr:choice-name(${b}, ${quote(a)})`;
            case 'count-items/2':
                return `if(string-length(${b}) = 0, 0, string-length(${b}) - string-length(translate(${b}, ${a}, '')) + 1)`;
            case 'round/1':
            case 'round/2':
                return `round(${halfUp(a)}, ${b || 0})`;
            case 'item-present/3':
                return `if(contains(concat(${a}, ${b}, ${a}), concat(${a}, ${c}, ${a})), 1, 0)`;
            default:
                return null;
        }
    }

    /** Some entries of a repeat only. The rule's own paths start from this field, not from those entries. */
    private filtered(nodes: Expression | undefined, rule: Expression | undefined): string {
        if (!nodes || !rule) return '';
        const absolute = mapExpression(rule, (e) => {
            const path = plainPath(e);
            return path === null ? e : parseExpression(resolvePath(this.ref, path));
        });
        return `${writeExpression(nodes)}[${writeExpression(absolute)}]`;
    }

    private index(): string | null {
        const repeat = sharedRepeat(this.ref, this.ref, this.facts.repeats);
        return repeat === null ? null : `position(${relativePath(this.ref, repeat)})`;
    }

    // ---- Paths, and yes or no ----

    private read(e: Expression, yesOrNo: boolean, place: Place): Expression {
        switch (e.kind) {
            case 'constant':
                return e;
            case 'minus':
                return { ...e, of: this.read(e.of, false, place) };
            case 'brackets':
                return { ...e, inside: this.read(e.inside, yesOrNo, place) };
            case 'binary':
                return this.readBinary(e, place);
            case 'call':
                return { ...e, args: e.args.map((a, i) => this.readArgument(e, a, i, yesOrNo, place)) };
            case 'path':
                return this.readPath(e, yesOrNo, place);
        }
    }

    private readArgument(call: Call, a: Expression, at: number, yesOrNo: boolean, place: Place): Expression {
        // `indexed-repeat(name, person, 2)` names fields and repeats as a whole, then which entry of them.
        const namesAll = call.name === 'indexed-repeat' && (at === 0 || at % 2 === 1);
        if (namesAll) return a;
        const named = call.name === 'jr:choice-name' && at === 1 ? this.namedIn(a, place) : null;
        return named ?? this.read(a, asksYesOrNo(call, at, yesOrNo), place);
    }

    /** The question in `jr:choice-name(…, '/data/person/village')`, as the text that names it from here. */
    private namedIn(e: Expression, place: Place): Expression | null {
        const path = e.kind === 'constant' ? e.text.slice(1, -1).trim() : '';
        if (!/^\/[^/'"[]+(?:\/[^/'"[]+)*$/.test(path)) return null;
        const near = this.localised(parseExpression(path) as Path, { at: place.at, inPredicate: false });
        return constant(quote(writeExpression(near)));
    }

    private readBinary(e: Extract<Expression, { kind: 'binary' }>, place: Place): Expression {
        const joins = e.operator === 'and' || e.operator === 'or';
        const left = this.read(e.left, joins, place);
        const right = this.read(e.right, joins, place);
        if (e.operator !== '=' && e.operator !== '!=') return { ...e, left, right };
        // A field worked out as yes or no holds 1 or 0, but some forms compare it with `'true'` or `true()`.
        const leftIsFlag = this.contentOf(e.left, place) === 'yes-no';
        const rightIsFlag = this.contentOf(e.right, place) === 'yes-no';
        return {
            ...e,
            left: (rightIsFlag && spelledOut(left)) || left,
            right: (leftIsFlag && spelledOut(right)) || right,
        };
    }

    private readPath(e: Path, yesOrNo: boolean, place: Place): Expression {
        const steps: (string | Expression)[] = [];
        let plain = '';
        for (const step of e.steps) {
            if (typeof step === 'string') {
                plain += step;
                steps.push(step);
                continue;
            }
            const at = e.head ? null : pathFrom(place.at, plain);
            steps.push(this.read(step, false, { at, inPredicate: true }));
        }
        const head = e.head && this.read(e.head, false, place);
        const path = head ? { ...e, head, steps } : this.localised({ ...e, head, steps }, place);
        return yesOrNo ? this.filledIn(path, this.contentOf(e, place)) : path;
    }

    /** `/data/person/age` as the age in this entry, when this is within an entry of `person`. */
    private localised(e: Path, place: Place): Expression {
        const firstPredicate = e.steps.findIndex((s) => typeof s !== 'string');
        const leading = e.steps.slice(0, firstPredicate < 0 ? undefined : firstPredicate);
        const path = leading.join('');
        if (!path.startsWith('/') || path.startsWith('//')) return e;
        const near = (from: string) => {
            const repeat = sharedRepeat(from, path, this.facts.repeats);
            return repeat === null || repeat === path ? null : relativePath(from, path);
        };
        const own = place.at === null ? null : near(place.at);
        const written = own ?? (place.inPredicate && near(this.ref) ? `current()/${near(this.ref)}` : null);
        if (!written) return e;
        const start = parseExpression(written) as Path;
        return { ...start, steps: [...start.steps, ...e.steps.slice(leading.length)] };
    }

    private contentOf(e: Expression, place: Place) {
        const path = plainPath(e);
        const field = path === null ? null : pathFrom(place.at, path);
        return field === null ? undefined : this.facts.fields.get(field)?.content;
    }

    private filledIn(e: Expression, content: ReturnType<RuleWriter['contentOf']>): Expression {
        if (content === undefined) return e;
        const path = writeExpression(e);
        const filled = `string-length(${path}) > 0`;
        if (content === 'text') return parseExpression(`(${filled})`);
        // What was calculated can also be the first day of 1970 or midnight, whose number is 0.
        const notZero = content === 'calculated' ? `string(${path}) != '0'` : `${path} != 0`;
        return parseExpression(`(${filled} and ${notZero})`);
    }
}

type Call = Extract<Expression, { kind: 'call' }>;
type Path = Extract<Expression, { kind: 'path' }>;

/** The form's field that a path leads to; null when it starts within another list. */
function pathFrom(at: string | null, path: string): string | null {
    return at === null && !path.startsWith('/') ? null : resolvePath(at ?? '', path);
}

/** The innermost repeat that both fields are in, or are. */
function sharedRepeat(a: string, b: string, repeats: ReadonlySet<string>): string | null {
    for (let at = a; at !== ''; at = at.slice(0, at.lastIndexOf('/'))) {
        if (repeats.has(at) && `${b}/`.startsWith(`${at}/`)) return at;
    }
    return null;
}

/** Whether an argument of a call is asked for as yes or no. */
function asksYesOrNo(call: Call, at: number, yesOrNo: boolean): boolean {
    if (call.name === 'not' || call.name === 'boolean') return true;
    if (call.name === 'if') return at === 0 || yesOrNo;
    if (call.name === 'checklist') return at >= 2;
    return call.name === 'weighted-checklist' && at >= 2 && at % 2 === 0;
}

function spelledOut(e: Expression): Expression | null {
    const text = writeExpression(e).replace(/^['"]|['"]$|\(\)$/g, '');
    if (text !== 'true' && text !== 'false') return null;
    return constant(text === 'true' ? "'1'" : "'0'");
}

/** `%A`, `%B` and `%Z` do not work in ODK Collect either; the engine would write them into the record as they are. */
function unknownDateCodes({ name, args }: Call): string[] {
    if (!['format-date', 'format-date-time'].includes(name) || args[1]?.kind !== 'constant') return [];
    const codes = args[1].text.match(/%[^YymnbdeaHhMS3]/g) ?? [];
    return codes.map((code) => `${name}(… ${code} …)`);
}

/** The first pattern written into a rule that the browser cannot run; null when it can run them all. */
export function wrongPattern(text: string): { pattern: string; reason: string } | null {
    let wrong: { pattern: string; reason: string } | null = null;
    mapExpression(parseExpression(text), (e) => {
        const pattern = e.kind === 'call' && e.name === 'regex' ? e.args[1] : undefined;
        const [, , literal] = /^(['"])([^]*)\1$/.exec(pattern?.kind === 'constant' ? pattern.text : '') ?? [];
        if (wrong || literal === undefined) return e;
        try {
            patternOf(literal);
        } catch (error) {
            wrong = { pattern: literal, reason: error instanceof Error ? error.message : String(error) };
        }
        return e;
    });
    return wrong;
}

/** Functions, and the operator `|`, that would come to nothing. */
export function unknownFunctions(text: string): string[] {
    const found: string[] = [];
    mapExpression(parseExpression(text), (e) => {
        if (e.kind === 'call' && !KNOWN.has(e.name)) found.push(`${e.name}()`);
        if (e.kind === 'call') found.push(...unknownDateCodes(e));
        if (e.kind === 'binary' && e.operator === '|') found.push('|');
        return e;
    });
    return found;
}
