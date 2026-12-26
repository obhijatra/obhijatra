// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode, RankNode, SelectNode } from '@getodk/xforms-engine';
import { COLUMN, ITEXT_ID, wholeList } from './itemsets';
import { leavesOf, startOf } from './nodes';
import { seenFrom } from './xpath';

/**
 * A list can lose a choice that a record holds: a household that has been visited, a colleague who has left. The
 * engine takes such an answer out without a word. Here the choice is offered as well, in the question that holds
 * it and nowhere else, so that the answer stays until a person changes it.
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
                readonly label: { readonly chunks: readonly { readonly expression?: string }[] } | null;
            } | null;
        } | null;
    };
    readonly evaluator: {
        evaluateNodes(path: string, options: object): { readonly value: readonly Row[] | null };
    };
    contextReference(): string;
}

/** Marks a row that is no longer in the list. No column of a list can have this name. */
export const GONE = ' gone';

/** Gives the values that a question holds and its list lacks, by its path and its field. */
export type GoneFrom = (path: string, field: string) => readonly string[] | undefined;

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
    private readonly rows = new WeakMap<ListQuestion, ReadonlyMap<string, Row>>();
    private readonly own = new WeakMap<ListQuestion, Map<Row, Row>>();
    private goneFrom: GoneFrom | null = null;

    /** `ownTexts` are the texts that show an answer from the entry in which the question stands. */
    constructor(private readonly ownTexts: ReadonlySet<string>) {}

    /** Questions that the engine makes from now on offer what this gives for them, and go on doing so. */
    take(goneFrom: GoneFrom | null): void {
        this.goneFrom = goneFrom;
    }

    /** What this question offers although its list no longer has it. */
    of(question: AnyNode): readonly string[] {
        return Array.from(this.rows.get(question as unknown as ListQuestion)?.keys() ?? []);
    }

    /** The rows of the question's list, with those that it offers besides. */
    complete(question: ListQuestion, rows: readonly Row[], tools: ListTools): readonly Row[] {
        const { itemset } = question.definition.bodyElement ?? {};
        const column = itemset?.value.expression ?? '';
        const more = COLUMN.test(column) ? this.rowsFor(question, column, tools) : null;
        if (!more) return this.spoken(question, rows, tools);
        const there = new Set(rows.map((r) => cellIn(r, column)));
        const gone = Array.from(more).flatMap(([value, row]) => (there.has(value) ? [] : [row]));
        return this.spoken(question, [...rows, ...gone], tools);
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
        if (known) return known;
        const values = this.goneFrom?.(question.contextReference(), question.definition.nodeset);
        if (!values) return null;
        const { nodes, label } = question.definition.bodyElement!.itemset!;
        const all = tools.rowsOf(wholeList(nodes.expression));
        const rows = new Map<string, Row>();
        for (const value of values) {
            const row = all.find((r) => cellIn(r, column) === value);
            const code = [column, label?.chunks[0]?.expression ?? ''];
            const cells = row ? copyOf(row) : code.map((name) => ({ name, children: [value] }));
            rows.set(value, tools.make({ name: 'item', children: [...cells, { name: GONE, children: [] }] }));
        }
        this.rows.set(question, rows);
        return rows;
    }
}

/** The answers that the engine left out of a record because their choices are not in the list, by path. */
export function lostIn(root: AnyNode): Map<string, readonly string[]> {
    const lost = new Map<string, readonly string[]>();
    for (const node of leavesOf(root)) {
        if ((node.nodeType !== 'select' && node.nodeType !== 'rank') || !node.currentState.relevant) continue;
        const { valueOptions } = (node as SelectNode | RankNode).currentState;
        const listed = new Set(valueOptions.map((o) => o.value));
        const held = startOf(node).split(/\s+/).filter(Boolean);
        const gone = held.filter((value) => !listed.has(value));
        if (gone.length > 0) lost.set(node.currentState.reference, gone);
    }
    return lost;
}
