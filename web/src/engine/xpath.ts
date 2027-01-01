// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * Reads and writes the XPath of a form's rules, so that they can be put in other words before the form engine
 * sees them. Nothing is evaluated here.
 */

export type Expression =
    /** A literal or a number, as written. */
    | { readonly kind: 'constant'; readonly text: string }
    | {
          readonly kind: 'binary';
          readonly operator: string;
          readonly left: Expression;
          readonly right: Expression;
      }
    | { readonly kind: 'minus'; readonly of: Expression }
    | { readonly kind: 'brackets'; readonly inside: Expression }
    | { readonly kind: 'call'; readonly name: string; readonly args: readonly Expression[] }
    /** Steps, separators and, as expressions, predicates: `/`, `data`, `/`, `hh`, [age > 5], `/`, `name`. */
    | {
          readonly kind: 'path';
          readonly head: Expression | null;
          readonly steps: readonly (string | Expression)[];
      };

const NAME = String.raw`[\p{L}_][\p{L}\p{N}\p{M}_.\-·]*`;
const TOKEN = new RegExp(
    String.raw`"[^"]*"|'[^']*'|\d+(?:\.\d*)?|\.\d+|${NAME}(?::(?!:)(?:${NAME}|\*))?|::|//|\.\.|[!<>]=|\S`,
    'gu',
);
const IS_NAME = new RegExp(`^${NAME}(?::(?:${NAME}|\\*))?$`, 'u');
const IS_CONSTANT = /^(?:["']|\.?\d)/;
const NODE_TESTS = new Set(['text', 'node', 'comment', 'processing-instruction']);

/** Loosest first. */
const OPERATORS: readonly (readonly string[])[] = [
    ['or'],
    ['and'],
    ['=', '!='],
    ['<', '<=', '>', '>='],
    ['+', '-'],
    ['*', 'div', 'mod'],
    ['|'],
];

class Reader {
    private at = 0;

    constructor(private readonly tokens: readonly string[]) {}

    whole(): Expression {
        const expression = this.binary(0);
        if (this.at < this.tokens.length) throw new SyntaxError(`unexpected ${this.tokens[this.at]}`);
        return expression;
    }

    private get next(): string | undefined {
        return this.tokens[this.at];
    }

    private take(expected?: string): string {
        const token = this.tokens[this.at++];
        if (token === undefined || (expected !== undefined && token !== expected)) {
            throw new SyntaxError(`expected ${expected ?? 'more'}, found ${token ?? 'the end'}`);
        }
        return token;
    }

    private binary(level: number): Expression {
        const operators = OPERATORS[level];
        if (!operators) return this.path();
        // A minus sign binds more tightly than `*` and less tightly than `|`.
        if (level === OPERATORS.length - 1 && this.next === '-') {
            this.at++;
            return { kind: 'minus', of: this.binary(level) };
        }
        let left = this.binary(level + 1);
        while (this.next !== undefined && operators.includes(this.next)) {
            const operator = this.take();
            left = { kind: 'binary', operator, left, right: this.binary(level + 1) };
        }
        return left;
    }

    private path(): Expression {
        const head = this.primary();
        const steps: (string | Expression)[] = [];
        if (head) this.predicates(steps);
        else if (this.next !== '/' && this.next !== '//') this.step(steps);
        while (this.next === '/' || this.next === '//') {
            steps.push(this.take());
            if (this.startsStep()) this.step(steps);
        }
        return head && steps.length === 0 ? head : { kind: 'path', head, steps };
    }

    private startsStep(): boolean {
        const { next } = this;
        return next !== undefined && (IS_NAME.test(next) || ['.', '..', '@', '*'].includes(next));
    }

    private step(steps: (string | Expression)[]): void {
        if (!this.startsStep()) throw new SyntaxError(`unexpected ${this.next ?? 'end'}`);
        let step = this.take();
        if (step === '@') step += this.take();
        if (this.next === '::') step += this.take() + this.take();
        if (this.next === '(') step += this.take() + this.take(')');
        steps.push(step);
        this.predicates(steps);
    }

    private predicates(steps: (string | Expression)[]): void {
        while (this.next === '[') {
            this.at++;
            steps.push(this.binary(0));
            this.take(']');
        }
    }

    private primary(): Expression | null {
        const { next } = this;
        if (next === undefined) throw new SyntaxError('unexpected end');
        if (next === '(') {
            this.at++;
            const inside = this.binary(0);
            this.take(')');
            return { kind: 'brackets', inside };
        }
        if (IS_CONSTANT.test(next)) return { kind: 'constant', text: this.take() };
        if (!IS_NAME.test(next) || NODE_TESTS.has(next) || this.tokens[this.at + 1] !== '(') return null;
        const name = this.take();
        this.take('(');
        const args: Expression[] = [];
        while (this.next !== ')') {
            if (args.length > 0) this.take(',');
            args.push(this.binary(0));
        }
        this.at++;
        return { kind: 'call', name, args };
    }
}

/** Throws a SyntaxError for what is not XPath. */
export function parseExpression(text: string): Expression {
    return new Reader(text.match(TOKEN) ?? []).whole();
}

export function writeExpression(e: Expression): string {
    switch (e.kind) {
        case 'constant':
            return e.text;
        case 'binary':
            return `${writeExpression(e.left)} ${e.operator} ${writeExpression(e.right)}`;
        case 'minus':
            return `-${writeExpression(e.of)}`;
        case 'brackets':
            return `(${writeExpression(e.inside)})`;
        case 'call':
            return `${e.name}(${e.args.map(writeExpression).join(', ')})`;
        case 'path': {
            const steps = e.steps.map((s) => (typeof s === 'string' ? s : `[${writeExpression(s)}]`));
            return (e.head ? writeExpression(e.head) : '') + steps.join('');
        }
    }
}

/** The same expression with every part of it changed, the innermost first. */
export function mapExpression(e: Expression, change: (e: Expression) => Expression): Expression {
    const inner = (part: Expression) => mapExpression(part, change);
    switch (e.kind) {
        case 'constant':
            return change(e);
        case 'binary':
            return change({ ...e, left: inner(e.left), right: inner(e.right) });
        case 'minus':
            return change({ ...e, of: inner(e.of) });
        case 'brackets':
            return change({ ...e, inside: inner(e.inside) });
        case 'call':
            return change({ ...e, args: e.args.map(inner) });
        case 'path':
            return change({
                ...e,
                head: e.head && inner(e.head),
                steps: e.steps.map((s) => (typeof s === 'string' ? s : inner(s))),
            });
    }
}

function shortStep(step: string): string {
    if (step === 'parent::node()') return '..';
    if (step === 'self::node()') return '.';
    return step.replace(/^child::/, '').replace(/^attribute::/, '@');
}

/** The same with `child::age` as `age`, `parent::node()` as `..` and `self::node()` as a dot. */
export function withShortSteps(e: Expression): Expression {
    return mapExpression(e, (part) => {
        if (part.kind !== 'path') return part;
        return { ...part, steps: part.steps.map((s) => (typeof s === 'string' ? shortStep(s) : s)) };
    });
}

/**
 * Whether a rule goes through the record in a way that JavaRosa does not know, such as `//age`, `ancestor::hh` or
 * `text()`. Expects short steps.
 */
export function takesOtherWays(e: Expression): boolean {
    let found = false;
    mapExpression(e, (part) => {
        if (part.kind !== 'path') return part;
        found ||= part.steps.some((s) => typeof s === 'string' && /^\/\/|^@\*|::|\(/.test(s));
        found ||= part.steps.some((step, i) => step === '*' && !(isInList(part) && i === ROWS));
        return part;
    });
    return found;
}

/** The place of the star in `instance('villages')/root/*`, the only one that JavaRosa knows: the rows of a list. */
const ROWS = ['/', 'root', '/'].length;
const isInList = ({ head }: Extract<Expression, { kind: 'path' }>) =>
    head?.kind === 'call' && head.name === 'instance';

/** A field seen from one place in a record: `/data/person/age` from `/data/person[2]/name` is `/data/person[2]/age`. */
export function seenFrom(place: string, path: string): string {
    const here = place.split('/');
    let together = true;
    const steps = path.split('/').map((step, i) => {
        together &&= here[i]?.replace(/\[\d+\]$/, '') === step;
        return together ? here[i] : step;
    });
    return steps.join('/');
}

/** The path as text when it is only names and dots: `/data/age`, `../age`. */
export function plainPath(e: Expression): string | null {
    if (e.kind !== 'path' || e.head || !e.steps.every((s) => typeof s === 'string')) return null;
    return e.steps.join('');
}

/** The path from one node of the form to another, as XPath steps: `../age`. */
export function relativePath(from: string, to: string): string {
    const a = from.split('/').slice(1);
    const b = to.split('/').slice(1);
    let same = 0;
    while (same < a.length && same < b.length && a[same] === b[same]) same++;
    const steps = [...a.slice(same).map(() => '..'), ...b.slice(same)];
    return steps.length === 0 ? '.' : steps.join('/');
}

/** Follows a relative path from a node of the form: `../age` from `/data/hh/name` is `/data/hh/age`. */
export function resolvePath(from: string, path: string): string {
    if (path.startsWith('/')) return path;
    const steps = from.split('/').slice(1);
    for (const step of path.split('/')) {
        if (step === '..') steps.pop();
        else if (step !== '.' && step !== '') steps.push(step);
    }
    return `/${steps.join('/')}`;
}

export function quote(text: string): string {
    if (!text.includes("'")) return `'${text}'`;
    if (!text.includes('"')) return `"${text}"`;
    const parts = text.split("'").map((part) => `'${part}'`);
    return `concat(${parts.join(`, "'", `)})`;
}
