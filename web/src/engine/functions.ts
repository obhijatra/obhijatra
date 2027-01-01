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
/** In the same way: what chance gave stays when a record is opened again. */
export const DRAWN_BEFORE = 'drawn-before';

const YES_OR_NO = new Set(
    `boolean boolean-from-string checklist contains empty ends-with false geofence is-selected lang not regex
    selected starts-with true weighted-checklist`.split(/\s+/),
);

const NUMBERS = new Set(
    `abs acos area asin atan atan2 ceiling cos count count-if count-items count-non-empty count-selected
    decimal-date-time decimal-time distance distance-between enclosed-area exp exp10 floor index int item-present
    last log log10 max max-if min min-if number pi position pow random round sin sqrt string-length sum sum-if
    tan`.split(/\s+/),
);

/** Functions that take all entries that a path leads to, by the number of what they are given. */
const OF_ALL = new Set(
    `area/1 checklist/3 concat/1 count/1 count-non-empty/1 distance/1 join/2 max/1 min/1 position/1 randomize/1
    randomize/2 sum/1 weighted-checklist/4`.split(/\s+/),
);

/**
 * A number moved up by less than it can be told apart by. The engine rounds 1.005 to 1.00, because the computer
 * holds it as slightly less, and -2.5 to -3. ODK Collect gives 1.01 and -2, and so must the browser.
 */
function halfUp(x: string): string {
    return `(${x}) + if(abs(${x}) < 1000000000000, abs(${x}) * 0.0000000000000004, 0)`;
}

export interface FieldFacts {
    /** By its type or its calculation: a field that is calculated has the type `string` in most forms. */
    readonly content: 'text' | 'number' | 'yes-no';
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
 * What a rule is for: it says yes or no, it is written into its field, or people see what it gives: on the form, in
 * the words of a choice, or as a list to choose from.
 */
export type Purpose = 'decides' | 'fills' | 'shows' | 'names' | 'offers';

/** Whether an expression says yes or no, rather than giving a number or a text. */
function isYesOrNo(e: Expression): boolean {
    if (e.kind === 'brackets') return isYesOrNo(e.inside);
    if (e.kind === 'binary') return !['+', '-', '*', 'div', 'mod', '|'].includes(e.operator);
    return e.kind === 'call' && YES_OR_NO.has(e.name);
}

/** Whether a function gives this argument on as it is. */
function givesOn(name: string, at: number): boolean {
    return (
        ['coalesce', 'once'].includes(name) ||
        (name === 'if' && at > 0) ||
        (name === 'indexed-repeat' && at === 0)
    );
}

/** Whether an expression can say yes or no, perhaps in one branch of `if()` only. */
export function canSayYesOrNo(e: Expression): boolean {
    if (e.kind === 'brackets') return canSayYesOrNo(e.inside);
    if (isYesOrNo(e)) return true;
    return e.kind === 'call' && e.args.some((a, at) => givesOn(e.name, at) && canSayYesOrNo(a));
}

/** Whether an expression at the field `ref` can come to a number, perhaps in one branch of `if()` only. */
export function canGiveNumber(e: Expression, ref: string, isNumber: (field: string) => boolean): boolean {
    const can = (part: Expression) => canGiveNumber(part, ref, isNumber);
    switch (e.kind) {
        case 'constant':
            return /^[\d.]/.test(e.text);
        case 'minus':
            return true;
        case 'brackets':
            return can(e.inside);
        case 'binary':
            return ['+', '-', '*', 'div', 'mod'].includes(e.operator);
        case 'call':
            return NUMBERS.has(e.name) || e.args.some((a, at) => givesOn(e.name, at) && can(a));
        case 'path': {
            const own = fromHere(e);
            const names = own?.steps.filter((s) => typeof s === 'string');
            return names !== undefined && isNumber(resolvePath(ref, names.join('')));
        }
    }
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
    /** Whether a path means all entries here, as in `count()`, and not one value. */
    readonly ofAll: boolean;
}

/**
 * Puts the rules about one field of a form in words that the browser engine knows, with the meaning they have in
 * ODK Collect, by which forms are written and tried out. This is the only place where the words of a rule change;
 * how the engine makes numbers, dates and patterns of values is set in library.ts. Three things differ here:
 *
 * - names of some functions;
 * - `/data/person/age`, written within an entry of `person`, is that same entry's age in Collect. For the engine
 *   it is the age of everyone, so it is written here as `../age`. The same holds for a path that is given as a
 *   text, to `jr:choice-name()`;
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
        const asked = purpose === 'offers' ? this.offered(standard) : standard;
        const read = this.read(asked, { at: this.ref, inPredicate: false, ofAll: purpose === 'offers' });
        if (purpose === 'fills') return writeExpression(this.filling(read));
        return writeExpression(purpose === 'offers' ? followed(read) : read);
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

    /**
     * `..[age > 17]`, for a question within an entry, means the entries beside its own, as pyxform writes it, and
     * `../about[age > 17]` the group "about" in each of them. This names their repeat: `../../person/about[age > 17]`.
     * For the dots of `..` pyxform puts a single one in the conditions too, so that `./././hh/size` there means
     * `current()/../../../hh/size`.
     */
    private offered(e: Expression): Expression {
        // In `randomize(${name}, ${seed})` only the first is the list, and the seed that of the own entry.
        if (e.kind === 'call') return { ...e, args: e.args.map((a, at) => (at ? a : this.offered(a))) };
        const own = e.kind === 'path' ? fromHere(e) : null;
        const names = own ? leading(own) : [];
        const path = names.join('');
        if (!own || !path.startsWith('..')) return e;
        const { repeats } = this.facts;
        const place = resolvePath(this.ref, path);
        const repeat = sharedRepeat(place, place, repeats);
        if (repeat === null || !`${topOf(this.ref, path)}/`.startsWith(`${repeat}/`)) return e;
        const isDots = /^[./]+$/.test(path);
        const asMeant = (part: Expression) => {
            if (part.kind !== 'path' || part.head) return part;
            const names = leading(part);
            const [, up, down] = /^(\.(?:\/\.\.?)+)(\/[^]+)$/.exec(names.join('')) ?? [];
            if (up === undefined || !isDots) return part;
            const steps = up.split('/').map((step) => (step === '.' ? path : step));
            const start = parseExpression(`current()/${steps.join('/')}${down}`) as Path;
            return { ...start, steps: [...start.steps, ...part.steps.slice(names.length)] };
        };
        const rest = own.steps.slice(names.length);
        const conditions = rest.map((s) => (typeof s === 'string' ? s : mapExpression(s, asMeant)));
        const around = repeat.slice(0, repeat.lastIndexOf('/'));
        const beside = parseExpression(relativePath(this.ref, around) + place.slice(around.length)) as Path;
        return { ...beside, steps: [...beside.steps, ...conditions] };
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
            case 'jr:itext/1':
                // The engine works out only once what names no path; this one leads to nothing. See library.ts.
                return `jr:itext(concat(${a}, /..))`;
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

    // ---- Paths ----

    private read(e: Expression, place: Place): Expression {
        switch (e.kind) {
            case 'constant':
                return e;
            case 'minus':
                return { ...e, of: this.read(e.of, { ...place, ofAll: false }) };
            case 'brackets':
                return { ...e, inside: this.read(e.inside, place) };
            case 'binary':
                return this.readBinary(e, place);
            case 'call':
                return { ...e, args: e.args.map((a, i) => this.readArgument(e, a, i, place)) };
            case 'path':
                return this.readPath(e, place);
        }
    }

    private readArgument(call: Call, a: Expression, at: number, place: Place): Expression {
        // `indexed-repeat(name, person, 2)` names fields and repeats as a whole, then which entry of them.
        const namesAll = call.name === 'indexed-repeat' && (at === 0 || at % 2 === 1);
        if (namesAll) return at > 0 ? this.ownEntries(a, call, place) : a;
        const named = call.name === 'jr:choice-name' && at === 1 ? this.namedIn(a, place) : null;
        // `sum(if(…, ../../hh/age, ../../hh/days))` adds up all entries too: `if()` gives its branches on as they are.
        const throughIf = call.name === 'if' && at > 0 && place.ofAll;
        const ofAll = throughIf || OF_ALL.has(`${call.name}/${call.args.length}`);
        return named ?? this.read(a, { ...place, ofAll });
    }

    /**
     * The repeat in `indexed-repeat(${age}, ${person}, 2)` as that of the own household, when this is within one: it is
     * the second person of this household. With `${hh}, 3, ${person}, 2` the form says itself which household it is.
     */
    private ownEntries(e: Expression, call: Call, place: Place): Expression {
        // pyxform writes some of them from here, such as `../../../person`, and any may have a condition.
        const inFull = (arg: Expression) =>
            arg.kind === 'path' && !arg.head ? pathFrom(place.at, leading(arg).join('')) : null;
        const repeat = plainPath(e) && inFull(e);
        const others = call.args.filter((arg, i) => i % 2 === 1 && arg !== e).map(inFull);
        const isIn = (other: string | null) => other !== null && !!repeat?.startsWith(`${other}/`);
        if (e.kind !== 'path' || !repeat) return e;
        return others.some(isIn) ? parseExpression(repeat) : this.localised(e, place);
    }

    /** The question in `jr:choice-name(…, '/data/person/village')`, as the text that names it from here. */
    private namedIn(e: Expression, place: Place): Expression | null {
        const path = e.kind === 'constant' ? e.text.slice(1, -1).trim() : '';
        if (!/^\/[^/'"[]+(?:\/[^/'"[]+)*$/.test(path)) return null;
        const near = this.localised(parseExpression(path) as Path, { ...place, inPredicate: false });
        return constant(quote(writeExpression(near)));
    }

    private readBinary(e: Extract<Expression, { kind: 'binary' }>, place: Place): Expression {
        const left = this.read(e.left, { ...place, ofAll: false });
        const right = this.read(e.right, { ...place, ofAll: false });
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

    private readPath(e: Path, place: Place): Expression {
        const steps: (string | Expression)[] = [];
        let plain = '';
        for (const step of e.steps) {
            if (typeof step === 'string') {
                plain += step;
                steps.push(step);
                continue;
            }
            const at = e.head ? null : pathFrom(place.at, plain);
            const inside = { at, inPredicate: true, ofAll: false };
            steps.push(this.whichOne(step, this.read(step, inside), inside));
        }
        const head = e.head && this.read(e.head, { ...place, ofAll: true });
        const read = { ...e, head, steps };
        return this.inOwnEntry(read, place) ?? (head ? read : this.localised(read, place));
    }

    /**
     * `person[if(${n} > 1, ${n}, 1)]` is the entry with that number. To the engine the field that `if()` gives on is
     * something that is there, so that all entries would be meant.
     */
    private whichOne(rule: Expression, read: Expression, place: Place): Expression {
        if (rule.kind === 'brackets') return this.whichOne(rule.inside, read, place);
        return rule.kind === 'call' && !NUMBERS.has(rule.name) && this.isNumber(rule, place)
            ? call('number', read)
            : read;
    }

    private isNumber(e: Expression, place: Place): boolean {
        if (e.kind === 'brackets') return this.isNumber(e.inside, place);
        if (e.kind !== 'call' || NUMBERS.has(e.name)) return canGiveNumber(e, '', () => false);
        const given = e.args.filter((_, at) => givesOn(e.name, at));
        return (
            given.length > 0 &&
            given.every((a) => this.isNumber(a, place) || this.contentOf(a, place) === 'number')
        );
    }

    /**
     * `../../hh/age`, within an entry of `hh` and where one value is needed, as the age in this entry. It is how
     * pyxform names an answer of the own household in the conditions of a list from a repeat. A path with a
     * condition of its own looks among all entries, and one with `//` at any depth.
     */
    private inOwnEntry(e: Path, place: Place): Path | null {
        const own = fromHere(e);
        const path = own && plainPath(own);
        const from = e.head ? this.ref : place.at;
        if (place.ofAll || !path || path.startsWith('/') || path.includes('//') || from === null) return null;
        const to = resolvePath(from, path);
        const repeat = sharedRepeat(from, to, this.facts.repeats);
        const top = topOf(from, path);
        if (repeat === null || top.length >= repeat.length) return null;
        const near = parseExpression(relativePath(from, to)) as Path;
        return e.head ? { ...e, steps: ['/', ...near.steps] } : near;
    }

    /** `/data/person/age` as the age in this entry, when this is within an entry of `person`. */
    private localised(e: Path, place: Place): Expression {
        const names = leading(e);
        const path = names.join('');
        if (!path.startsWith('/') || path.startsWith('//')) return e;
        const near = (from: string) => {
            const { repeats } = this.facts;
            const repeat = sharedRepeat(from, path, repeats);
            if (repeat !== path) return repeat && relativePath(from, path);
            // The repeat in which this stands means all its entries, but not those of another household.
            const around = path.slice(0, path.lastIndexOf('/'));
            if (sharedRepeat(from, around, repeats) === null) return null;
            return relativePath(from, around) + path.slice(around.length);
        };
        const own = place.at === null ? null : near(place.at);
        const written = own ?? (place.inPredicate && near(this.ref) ? `current()/${near(this.ref)}` : null);
        if (!written) return e;
        const start = parseExpression(written) as Path;
        return { ...start, steps: [...start.steps, ...e.steps.slice(names.length)] };
    }

    /** What is in the field that a path leads to, whatever conditions it has on the way. */
    private contentOf(e: Expression, place: Place) {
        const own = e.kind === 'path' ? fromHere(e) : null;
        const path = own?.steps.filter((step) => typeof step === 'string').join('');
        const field = path === undefined ? null : pathFrom(own === e ? place.at : this.ref, path);
        return field === null ? undefined : this.facts.fields.get(field)?.content;
    }
}

type Call = Extract<Expression, { kind: 'call' }>;
type Path = Extract<Expression, { kind: 'path' }>;

/** The steps of a path up to its first condition. */
function leading({ steps }: Path): readonly string[] {
    const end = steps.findIndex((s) => typeof s !== 'string');
    return steps.slice(0, end < 0 ? undefined : end) as readonly string[];
}

/** A path from this field without `current()/`, which says the same outside square brackets; null for one of a list. */
function fromHere(e: Path): Path | null {
    if (!e.head) return e;
    return e.head.kind === 'call' && e.head.name === 'current'
        ? { ...e, head: null, steps: e.steps.slice(1) }
        : null;
}

/**
 * The engine takes a list's path from the question for a full one, which leads to the entries of all households. It
 * leaves alone what stands in brackets, and follows it from the question.
 */
function followed(e: Expression): Expression {
    const own = e.kind === 'path' ? fromHere(e) : null;
    return own && !String(own.steps[0]).startsWith('/') ? { kind: 'brackets', inside: own } : e;
}

/** How far up a path goes before it comes down again. */
const topOf = (from: string, path: string): string => resolvePath(from, path.replace(/[^./].*$/, ''));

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

/** A calculation by chance, so that a record that is opened again keeps what it has; see library.ts. */
export function keepingDraws(text: string): string {
    const rule = parseExpression(text);
    let isDrawn = false;
    mapExpression(rule, (e) => {
        isDrawn ||= e.kind === 'call' && (e.name === 'random' || e.name === 'uuid');
        return e;
    });
    return isDrawn ? writeExpression(call(DRAWN_BEFORE, rule)) : text;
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
