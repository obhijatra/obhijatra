// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * How the rules of a form read what is in a record. The engine reads it by the letter of XPath; JavaRosa, by which
 * forms are written and tried out, does it otherwise, and so does the browser:
 *
 * - what does not apply is not there: a path leads only to questions, groups and entries that apply, so that nobody
 *   who refused is counted. A condition in square brackets still looks at all of them;
 * - a path that leads to nothing gives an empty text, also when it is compared with something;
 * - an answer on its own means "yes" when something is in it, other than the number 0, and a path to several means
 *   "yes" when one of them does. An entry of a repeat that a path leads to is there, whatever is in it;
 * - two texts are equal letter by letter, `007` is not `7`. With a number they are compared as numbers;
 * - a whole number in a question that takes decimals reads `5`, though the record has `5.0`.
 *
 * All paths of all rules are resolved in one function of the engine, and that is where these things are set.
 */

/** A question, a group, an entry of a repeat, or a row of a list. */
export interface Node {
    /** Rows of a list have none: they always apply. */
    readonly isRelevant?: () => boolean;
    readonly valueType?: string;
    readonly definition?: {
        readonly bind?: { readonly bindElement: { getAttribute(name: string): string | null } };
    };
}

/** What an expression comes to. */
export interface Value {
    readonly type: 'NODE' | 'STRING' | 'NUMBER' | 'BOOLEAN';
    toBoolean(): boolean;
    toString(): string;
    toNumber(): number;
}

/** One of the nodes that a path leads to. */
interface NodeValue extends Value {
    readonly value: Node;
    eq(other: Value): boolean;
}

/** What a path leads to; also what an expression is about. */
export interface Nodes<T extends object = Node> extends Value, Iterable<Nodes<T>> {
    /** What the whole expression is about. */
    readonly evaluationContextNode: T;
    first(): NodeValue | null;
    some(isWanted: (value: Value) => boolean): boolean;
    evaluateLocationPathExpression(path: Path): Nodes<T>;
}

interface Path {
    evaluateNodes(context: Nodes): ReadonlySet<Node>;
}

/** Set by prepare.ts on the bind of a field that holds a number, or can do so because it is calculated. */
export const HOLDS_NUMBER = 'holds-number';

type Asked = (node: object, isRelevant: () => boolean) => boolean;

/** Who says whether a part of the record applies. */
let ask: Asked = (_, isRelevant) => isRelevant();

/** While a record or an entry begins, triggers.ts says so. Gives what puts an end to it. */
export function askInstead(other: Asked): () => void {
    const before = ask;
    ask = other;
    return () => (ask = before);
}

/** For one path only: what is worked out on the way must not come from what is hidden. */
let isForAll = false;

/** Resolves the first path in this work to all that it leads to, also what does not apply. */
export function alsoHidden<T>(work: () => T): T {
    isForAll = true;
    try {
        return work();
    } finally {
        isForAll = false;
    }
}

function applying(nodes: ReadonlySet<Node>, self: Node): ReadonlySet<Node> {
    // Whether a question applies can depend on what it holds itself, so it is not asked about itself.
    const applies = (node: Node) => node === self || ask(node, node.isRelevant!);
    for (const node of nodes) {
        // A list can have 50,000 rows.
        if (!node.isRelevant) return nodes;
        if (!applies(node)) return new Set(Array.from(nodes).filter(applies));
    }
    return nodes;
}

/** Whether this is a number, in a field that can hold one. A calculation that gives `007` gives a text. */
function isNumber({ definition }: Node, text: string): boolean {
    const canBe = typeof definition?.bind?.bindElement.getAttribute(HOLDS_NUMBER) === 'string';
    return canBe && /^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:e[-+]\d+)?$/.test(text);
}

/** Whether this is an entry of a repeat or a group, and no answer. */
const isPart = ({ value }: NodeValue) => Boolean(value.isRelevant) && value.valueType === undefined;

const MOMENTS = ['date', 'time', 'dateTime'];

/** What is compared letter by letter with another text. A day and a moment can be the same, written in two ways. */
function isText(value: Value): boolean {
    if (value.type !== 'NODE') return value.type === 'STRING';
    const { value: node } = value as NodeValue;
    return !MOMENTS.includes(node.valueType ?? '') && !isNumber(node, value.toString());
}

/** `about` is an expression's subject in any record, and `nothing` an empty text. */
export function readLikeJavaRosa(about: Nodes<object>, nothing: Value): void {
    const nodes = Object.getPrototypeOf(about) as Nodes;
    const node = Object.getPrototypeOf(about.first()) as NodeValue;
    const Found = nodes.constructor as new (from: Nodes, found: ReadonlySet<Node>) => Nodes;
    const { some } = nodes;
    const { toString } = node;
    /** What all values have in common, numbers among them. */
    const values = Object.getPrototypeOf(node) as NodeValue;
    const { eq } = values;

    values.eq = function (other) {
        if (this.type === 'BOOLEAN' || other.type === 'BOOLEAN' || 'some' in other)
            return eq.call(this, other);
        if (isText(this) && isText(other)) return this.toString() === other.toString();
        // To a computer 0.7 + 0.2 + 0.1 is slightly less than 1.
        return eq.call(this, other) || Math.abs(this.toNumber() - other.toNumber()) < 1e-12;
    };
    nodes.evaluateLocationPathExpression = function (path) {
        const all = isForAll;
        isForAll = false;
        const found = path.evaluateNodes(this);
        return new Found(this, all ? found : applying(found, this.evaluationContextNode));
    };
    // Every comparison with a path goes through here.
    nodes.some = function (isWanted) {
        return this.first() ? some.call(this, isWanted) : isWanted(nothing);
    };
    nodes.toBoolean = function () {
        return some.call(this, (found) => isPart(found as NodeValue) || found.toBoolean());
    };
    node.toBoolean = function () {
        const text = this.toString();
        return text !== '' && !(isNumber(this.value, text) && Number(text) === 0);
    };
    node.toString = function () {
        const text = toString.call(this);
        return this.value.valueType === 'decimal' ? text.replace(/\.0$/, '') : text;
    };
}
