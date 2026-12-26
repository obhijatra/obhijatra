// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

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
    contains cos count count-non-empty count-selected current date decimal-date-time decimal-time digest distance
    ends-with exp exp10 false floor format-date format-date-time geofence id if indexed-repeat instance int
    jr:choice-name jr:itext join lang last local-name log log10 max min name namespace-uri normalize-space not now
    number once pi position pow pulldata random randomize regex round selected selected-at sin sqrt starts-with
    string string-length substr substring substring-after substring-before sum tan today translate true uuid
    weighted-checklist`.split(/\s+/),
);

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

/** What the rules of one form have to be read with. */
export interface FormFacts {
    /** Paths of every repeat. */
    readonly repeats: ReadonlySet<string>;
    /** Paths of every field, and what is in it. */
    readonly fields: ReadonlyMap<string, 'text' | 'number' | 'calculated' | 'yes-no'>;
    /** The root's `version`, for `version()`. */
    readonly version: string;
}

/** Whether an expression says yes or no, rather than giving a number or a text. */
export function isYesOrNo(e: Expression): boolean {
    if (e.kind === 'brackets') return isYesOrNo(e.inside);
    if (e.kind === 'binary') return !['+', '-', '*', 'div', 'mod', '|'].includes(e.operator);
    if (e.kind !== 'call') return false;
    if (e.name === 'if') return e.args.length === 3 && e.args.slice(1).every(isYesOrNo);
    return YES_OR_NO.has(e.name);
}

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
 * ODK Collect, by which forms are written and tried out. Three things differ:
 *
 * - names of some functions;
 * - `/data/person/age`, written within an entry of `person`, is that same entry's age in Collect. For the engine
 *   it is the age of everyone, so it is written here as `../age`;
 * - a field on its own as a yes-or-no question is "yes" in Collect when something is in it. For the engine it is
 *   "yes" whenever the field exists, even when it is empty or holds 0.
 */
export class RuleWriter {
    constructor(
        private readonly facts: FormFacts,
        private readonly ref: string,
    ) {}

    /** `yesOrNo` is for rules such as `relevant`, where the answer decides something. */
    rewrite(text: string, yesOrNo: boolean): string {
        const standard = mapExpression(parseExpression(text), (e) =>
            e.kind === 'call' ? (this.standard(e.name, e.args) ?? e) : e,
        );
        return writeExpression(this.read(standard, yesOrNo, { at: this.ref, inPredicate: false }));
    }

    // ---- Functions with other names ----

    /**
     * Says in standard XPath what some forms ask for with other function names. Only those with one clear meaning
     * are here; conformance/web-gaps.md lists the rest, which are refused when the form is opened.
     */
    private standard(name: string, args: readonly Expression[]): Expression | null {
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
        return namesAll ? a : this.read(a, asksYesOrNo(call, at, yesOrNo), place);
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
        return field === null ? undefined : this.facts.fields.get(field);
    }

    private filledIn(e: Expression, content: ReturnType<RuleWriter['contentOf']>): Expression {
        if (content === undefined) return e;
        const path = writeExpression(e);
        const filled = `string-length(${path}) > 0`;
        return parseExpression(content === 'text' ? `(${filled})` : `(${filled} and ${path} != 0)`);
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
    return { kind: 'constant', text: text === 'true' ? "'1'" : "'0'" };
}

/** `%A`, `%B` and `%Z` do not work in ODK Collect either; the engine would write them into the record as they are. */
function unknownDateCodes({ name, args }: Call): string[] {
    if (!['format-date', 'format-date-time'].includes(name) || args[1]?.kind !== 'constant') return [];
    const codes = args[1].text.match(/%[^YymnbdeaHhMS3]/g) ?? [];
    return codes.map((code) => `${name}(… ${code} …)`);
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
