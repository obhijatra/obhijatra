// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode, RankNode, SelectNode } from '@getodk/xforms-engine';
import { COLUMN, ITEXT_ID, narrowedBy, wholeList } from './itemsets';
import { leavesOf, startOf } from './nodes';
import type { SessionMode } from './types';
import { seenFrom } from './xpath';

/**
 * A list can lose a choice that a record holds: a household that has been visited, a colleague who has left. The
 * engine takes such an answer out without a word. Here the choice is offered as well, in the question that holds
 * it and nowhere else, so that the answer stays until a person changes it, or changes an answer that rules it out
 * for certain: a household of one village is no answer once another village is chosen.
 */

/** A row of a list, or one of its cells, as the engine keeps them. */
interface Row {
    readonly childElements?: readonly Row[];
    readonly qualifiedName?: { readonly localName: string };
    readonly definition?: { readonly qualifiedName: { readonly localName: string } };
    getXPathChildNodes(): readonly Row[];
    getXPathValue(): string;
}

interface RowParts {
    readonly name: object | string;
    readonly children: readonly (RowParts | string)[];
}

/** What the engine gives for the work here. */
export interface ListTools {
    rowsOf(path: string): readonly Row[];
    /** A row that belongs to no list. */
    make(parts: RowParts): Row;
}

/** What the engine asks for the place where the device is, with what else belongs to one record. */
export interface Provider {
    getLocation(): Promise<string>;
    readonly offers: Offers;
}

/** A question with choices, as far as it is made when its list is first read. */
export interface ListQuestion {
    readonly instanceConfig?: { readonly geolocationProvider?: Provider };
    readonly definition: {
        readonly nodeset: string;
        readonly bodyElement?: {
            readonly itemset?: {
                readonly nodes: { readonly expression: string };
                readonly value: { readonly expression: string };
                readonly label: {
                    readonly chunks: readonly { readonly expression?: string; readonly source?: string }[];
                } | null;
            } | null;
        } | null;
    };
    readonly evaluator: {
        evaluateNodes(path: string, options: object): { readonly value: readonly Row[] | null };
    };
    contextReference(): string;
}

/** How the engine keeps the answer to a question with choices: as it was given, also what the list lacks. */
interface Answered {
    valueState: readonly [get: () => readonly string[], set: unknown];
}

/** A question that has its choices put in order, while the engine makes it. */
interface Ranking extends ListQuestion, Answered {
    readonly nodeType: 'rank';
    /** The engine makes this once it has read the list for the first time and has taken over `valueState`. */
    readonly mapOptionsByValue?: () => ReadonlyMap<string, unknown>;
}

function isRanking(question: ListQuestion): question is Ranking {
    return (question as Partial<Ranking>).nodeType === 'rank';
}

/** The rankings as they were given, whatever their lists have now. */
const givenOrders = new WeakMap<object, () => readonly string[]>();

function givenIn(question: Answered): readonly string[] {
    return (givenOrders.get(question) ?? question.valueState[0])();
}

/**
 * A ranking is about all choices of its list. When one has left the list or joined it, the engine puts what is new
 * at the end, in an order that nobody gave. Here there is no answer then, so that the question is asked again.
 */
function mustBeWhole(question: Ranking): void {
    if (question.mapOptionsByValue) return;
    const [get, set] = question.valueState;
    const isWhole = (order: readonly string[]) => {
        const choices = question.mapOptionsByValue!();
        return order.length === choices.size && order.every((value) => choices.has(value));
    };
    givenOrders.set(question, get);
    question.valueState = [() => (isWhole(get()) ? get() : []), set];
}

/**
 * What a ranking still has of the choices that have left its list: nothing once a choice has joined the list, for
 * then it is given anew.
 */
function stillRanked(question: Ranking, listed: ReadonlySet<string>): (value: string) => boolean {
    const order = givenIn(question);
    const isWhole = Array.from(listed).every((value) => order.includes(value));
    return (value) => isWhole && order.includes(value);
}

/** Marks a row that is no longer in the list. No column of a list can have this name. */
export const GONE = ' gone';

/** The answers that the choices of a list have to equal, by the conditions of its filter; see `narrowedBy`. */
export type Narrowing = readonly (readonly string[])[];

/** Whether the choices that were right for the earlier answers cannot be right for those of now. */
export function isRuledOut(before: Narrowing, now: Narrowing): boolean {
    return before.some((answers, i) => {
        const given = answers.filter((a) => a !== '');
        return given.length > 0 && !given.some((a) => now[i]?.includes(a));
    });
}

/** What a question holds and its list lacks. */
export interface Gone {
    readonly values: readonly string[];
    /** The answers that narrowed the list down, when it is known already with which this belongs together. */
    readonly narrowed?: Narrowing | undefined;
}

/** Gives it by the path and the field of the question. */
export type GoneFrom = (path: string, field: string) => Gone | undefined;

/** What an answer says; a repeat or a group says nothing by itself. */
function textIn(node: Row): string {
    return 'setEncodedValue' in node ? node.getXPathValue() : '';
}

function cellsOf(row: Row): { name: { localName: string }; value: string }[] {
    return (row.childElements ?? row.getXPathChildNodes()).flatMap((cell) => {
        const name = cell.qualifiedName ?? cell.definition?.qualifiedName;
        return name ? [{ name, value: cell.getXPathValue() }] : [];
    });
}

function cellIn(row: Row, column: string): string | undefined {
    return cellsOf(row).find((c) => c.name.localName === column)?.value;
}

function copyOf(row: Row): RowParts[] {
    return cellsOf(row).map(({ name, value }) => ({ name, children: [value] }));
}

/** The question that a row was made for. */
const questions = new WeakMap<Row, ListQuestion>();

/** What a choice shows of the entry in which its question stands; `FROM_QUESTION` in the words of the form. */
export function fromQuestion(row: Row, path: string): readonly Row[] {
    const question = questions.get(row);
    if (!question) return [];
    const { evaluator, contextReference } = question;
    return evaluator.evaluateNodes(seenFrom(contextReference(), path), { contextNode: question }).value ?? [];
}

/** What one record offers beyond what the form's lists give. */
export class Offers {
    /** Null for a question that offers nothing besides, which it does for good. */
    private readonly rows = new WeakMap<ListQuestion, ReadonlyMap<string, Row> | null>();
    private readonly own = new WeakMap<ListQuestion, Map<Row, Row>>();
    /** The answers that narrowed a list down when its question was answered. */
    private readonly narrowed = new WeakMap<ListQuestion, Narrowing>();
    private readonly unsettled = new Set<ListQuestion>();
    /** The paths of such answers, by the list. */
    private readonly paths = new Map<string, readonly string[]>();
    private goneFrom: GoneFrom | null = null;

    /** `ownTexts` are the texts that show an answer from the entry in which the question stands. */
    constructor(
        private readonly ownTexts: ReadonlySet<string>,
        private readonly mode: SessionMode,
    ) {}

    /** Questions that the engine makes from now on offer what this gives for them, and go on doing so. */
    take(goneFrom: GoneFrom): void {
        this.goneFrom = goneFrom;
    }

    /** Whether a record is being opened that was there before. */
    get isArriving(): boolean {
        return this.goneFrom !== null;
    }

    /** For the end of `take`, when the record that is opened has all its answers. */
    settle(): void {
        this.goneFrom = null;
        for (const question of this.unsettled) this.narrowed.set(question, this.narrowing(question));
        this.unsettled.clear();
    }

    /** What this question offers although its list no longer has it. */
    of(node: AnyNode): readonly string[] {
        const question = node as unknown as ListQuestion;
        return this.isStill(question) ? Array.from(this.rows.get(question)?.keys() ?? []) : [];
    }

    /** The answers that narrow the list of this question down at the moment. */
    narrowingOf(node: AnyNode): Narrowing {
        return this.narrowing(node as unknown as ListQuestion);
    }

    private narrowing(question: ListQuestion): Narrowing {
        const list = question.definition.bodyElement?.itemset?.nodes.expression ?? '';
        const paths = this.paths.get(list) ?? narrowedBy(list);
        this.paths.set(list, paths);
        return paths.map((path) =>
            (question.evaluator.evaluateNodes(path, { contextNode: question }).value ?? []).map(textIn),
        );
    }

    /** Whether what it offers besides can still be right. Always reads the answers, so that the engine asks again. */
    private isStill(question: ListQuestion): boolean {
        const now = this.narrowing(question);
        return !isRuledOut(this.narrowed.get(question) ?? now, now);
    }

    /** The rows of the question's list, with those that it offers besides. */
    complete(question: ListQuestion, listed: readonly Row[], tools: ListTools): readonly Row[] {
        const { itemset } = question.definition.bodyElement ?? {};
        const column = itemset?.value.expression ?? '';
        const rows = isRanking(question) ? this.toRank(question, listed, column) : listed;
        const more = COLUMN.test(column) ? this.rowsFor(question, column, tools) : null;
        if (!more || !this.isStill(question)) return this.spoken(question, rows, tools);
        const there = new Set(rows.map((r) => cellIn(r, column) ?? ''));
        const isKept = isRanking(question) ? stillRanked(question, there) : () => true;
        const gone = Array.from(more).filter(([value]) => !there.has(value) && isKept(value));
        return this.spoken(question, [...rows, ...gone.map(([, row]) => row)], tools);
    }

    /** Looking at a record shows what was ranked, not what has joined the list since. */
    private toRank(question: Ranking, rows: readonly Row[], column: string): readonly Row[] {
        if (this.mode !== 'view') mustBeWhole(question);
        if (this.mode !== 'view' || !COLUMN.test(column)) return rows;
        const [get] = question.valueState;
        const order = get();
        return order.length === 0 ? rows : rows.filter((r) => order.includes(cellIn(r, column) ?? ''));
    }

    /** A row whose words depend on the question becomes a row of that question. */
    private spoken(question: ListQuestion, rows: readonly Row[], tools: ListTools): readonly Row[] {
        if (this.ownTexts.size === 0) return rows;
        const own = this.own.get(question) ?? new Map<Row, Row>();
        this.own.set(question, own);
        return rows.map((row) => {
            if (!this.ownTexts.has(cellIn(row, ITEXT_ID) ?? '')) return row;
            const copy = own.get(row) ?? tools.make({ name: 'item', children: copyOf(row) });
            own.set(row, copy);
            questions.set(copy, question);
            return copy;
        });
    }

    private rowsFor(
        question: ListQuestion,
        column: string,
        tools: ListTools,
    ): ReadonlyMap<string, Row> | null {
        const known = this.rows.get(question);
        if (known !== undefined) return known;
        this.rows.set(question, null);
        const gone = this.goneFrom?.(question.contextReference(), question.definition.nodeset);
        if (!gone) return null;
        if (gone.narrowed === undefined) this.unsettled.add(question);
        else this.narrowed.set(question, gone.narrowed);
        const { nodes, label } = question.definition.bodyElement!.itemset!;
        const all = tools.rowsOf(wholeList(nodes.expression));
        const rows = new Map<string, Row>();
        for (const value of gone.values) {
            const row = all.find((r) => cellIn(r, column) === value);
            const code = [column, label?.chunks[0]?.expression ?? ''];
            const cells = row ? copyOf(row) : code.map((name) => ({ name, children: [value] }));
            rows.set(value, tools.make({ name: 'item', children: [...cells, { name: GONE, children: [] }] }));
        }
        this.rows.set(question, rows);
        return rows;
    }
}

export function isFromList(node: AnyNode): node is SelectNode | RankNode {
    return node.nodeType === 'select' || node.nodeType === 'rank';
}

/** The answer as it was given, with the choices that have left the list and come back when it has them again. */
export function givenTo(node: SelectNode | RankNode): string {
    return givenIn(node as unknown as Answered).join(' ');
}

/** Those choices of an answer that the question does not offer. */
export function notOffered(node: SelectNode | RankNode, answer: string): string[] {
    // A single choice is one value, which can have a space in it.
    const isOne = node.nodeType === 'select' && node.selectType === 'select1';
    const chosen = isOne ? [answer] : answer.split(/\s+/);
    const offered = new Set(node.currentState.valueOptions.map((o) => o.value));
    return chosen.filter((value) => value !== '' && !offered.has(value));
}

/** The answers that the engine left out of a record because their choices are not in the list, by path. */
export function lostIn(root: AnyNode): Map<string, Gone> {
    const lost = new Map<string, Gone>();
    for (const node of leavesOf(root)) {
        if (!isFromList(node) || !node.currentState.relevant) continue;
        const answer = startOf(node);
        const values = node.currentState.instanceValue === answer ? [] : notOffered(node, answer);
        if (values.length > 0) lost.set(node.currentState.reference, { values });
    }
    return lost;
}
