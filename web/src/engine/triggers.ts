// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode } from '@getodk/xforms-engine';
import { ONE_TIME, type HiddenAnswers } from './draft';
import { CONTROLS } from './layout';
import { calculationOf, decoded, fieldsOf, isLeaf } from './nodes';
import type { ListQuestion } from './offers';
import { alsoHidden, askInstead } from './reading';
import { ODK, XFORMS } from './xml';
import { parseExpression, seenFrom } from './xpath';

/** One thing that the form fills in by itself, such as when a question gets another answer. */
export interface Trigger {
    /** The field that is filled in. */
    readonly target: string;
    /** The expression that says with what; null for the place where the device is. */
    readonly value: string | null;
}

/** When a form works out first answers, by the names that these moments have in it. */
const STARTS = {
    /** A new record begins. */
    record: 'odk-instance-first-load',
    /** A record is opened, new or not. */
    opened: 'odk-instance-load',
    /** An entry is added to a repeat. */
    entry: 'odk-new-repeat',
} as const;
export type Start = keyof typeof STARTS;

export interface Triggers {
    /** By the field of the question that sets them off. */
    readonly byQuestion: ReadonlyMap<string, readonly Trigger[]>;
    /** By the moment that sets them off, in the order in which they are carried out. */
    readonly atStart: Readonly<Record<Start, readonly Trigger[]>>;
}

const CHANGED = 'xforms-value-changed';
/** Questions that set each other off without coming to rest must not freeze a phone. */
const MOST_IN_TURN = 100;

function isAction(element: Element): boolean {
    const { namespaceURI, localName } = element;
    return (
        (namespaceURI === XFORMS && localName === 'setvalue') ||
        (namespaceURI === ODK && localName === 'setgeopoint')
    );
}

function eventsOf(action: Element): string[] {
    return (action.getAttribute('event') ?? '').split(/\s+/).filter(Boolean);
}

function valueOf(action: Element): string | null {
    if (action.localName === 'setgeopoint') return null;
    const text = action.textContent ?? '';
    return action.getAttribute('value') || (text.includes("'") ? `"${text}"` : `'${text}'`);
}

/**
 * What the form fills in, in the order in which that is done: before an entry within another entry come the actions
 * of the one around it, which pyxform writes after it.
 */
function actionsIn(doc: Document): Element[] {
    const repeats = Array.from(doc.getElementsByTagNameNS(XFORMS, 'repeat'));
    const actions = Array.from(doc.getElementsByTagName('*')).filter(isAction);
    const at = new Map(actions.map((a) => [a, repeats.indexOf(a.closest('repeat')!)]));
    return actions.sort((a, b) => at.get(a)! - at.get(b)!);
}

/** An action without a field, or with a rule that is none, stays in the form: the engine says what is wrong. */
function isWhole({ target, value }: Trigger): boolean {
    try {
        parseExpression(value ?? "''");
        return target !== '';
    } catch {
        return false;
    }
}

/**
 * Takes out of the form what it fills in by itself, for the session to do. The engine sets triggers off whenever a
 * value changes, also when a question goes away or comes back, and so writes over what a person has corrected.
 * And it leaves out the first answers of questions that do not apply when the record or the entry begins.
 */
export function takeTriggers(doc: Document, targetOf: (action: Element) => string): Triggers {
    const byQuestion = new Map<string, Trigger[]>();
    const atStart: Record<Start, Trigger[]> = { record: [], opened: [], entry: [] };
    for (const action of actionsIn(doc)) {
        const trigger = { target: targetOf(action), value: valueOf(action) };
        if (!isWhole(trigger)) continue;
        const events = new Set(eventsOf(action));
        for (const [start, event] of Object.entries(STARTS) as [Start, string][]) {
            if (events.delete(event)) atStart[start].push(trigger);
        }
        const control = action.parentElement;
        if (control && CONTROLS.has(control.localName) && events.delete(CHANGED)) {
            const source = control.getAttribute('ref')?.trim() ?? '';
            byQuestion.set(source, [...(byQuestion.get(source) ?? []), trigger]);
        }
        if (events.size === 0) action.remove();
        else action.setAttribute('event', Array.from(events).join(' '));
    }
    return { byQuestion, atStart };
}

/** What the engine's nodes can do and its own types do not say. */
interface Fillable {
    /** What a rule reads here: nothing while the question does not apply. */
    getXPathValue: () => string;
    /** The words of a choice, as `jr:choice-name()` looks them up; only for questions with choices. */
    getChoiceName?: (value: string) => string | null;
    readonly contextNode: unknown;
    readonly evaluator: {
        evaluateString(rule: string, options: object): { value: string | null; error: Error | null };
        evaluateNodes(path: string, options: object): { value: readonly AnyNode[] | null };
    };
    setActionError(error: Error | null): void;
}

function inside(node: AnyNode): Fillable {
    return node as unknown as Fillable;
}

function evaluated(node: AnyNode, rule: string): { value: string; error: Error | null } {
    const { evaluator, contextNode } = inside(node);
    const { value, error } = evaluator.evaluateString(rule, { contextNode });
    return { value: value ?? '', error };
}

/** A field that is due to be filled in. */
interface Step {
    readonly node: AnyNode;
    readonly value: Trigger['value'];
    /** The record or the entry that begins with it; null when a person's answer has set it off. */
    readonly beginning: AnyNode | null;
    /** How many came before it, each set off by the last. */
    readonly turn: number;
}

export interface TriggerHost {
    readonly canWrite: boolean;
    readonly hidden: HiddenAnswers;
    /** The place where the device is, as a record writes it; empty when it cannot be had. */
    place(): Promise<string>;
    /** The rest of the form follows once, when all of the work is done. */
    atOnce(work: () => void): void;
    settle(): void;
}

/** Carries out what the form fills in by itself in one record. */
export class TriggerRunner {
    /** The part of the record in which the rule at hand may read what does not apply. */
    private uncovered: AnyNode | null = null;
    /** Whether the last rule may have read what has yet to follow the answers that were just written. */
    private mayBeBehind = false;
    /** The calculations that the rule at hand has read. */
    private readonly calculated = new Map<AnyNode, string>();

    constructor(
        private readonly triggers: Triggers,
        private readonly host: TriggerHost,
    ) {}

    /** For a question that has just been given another answer. */
    run(source: AnyNode): void {
        this.carryOut(this.setOffBy({ node: source, beginning: null, turn: 0 }));
    }

    /**
     * Fills in the first answers of a record or of entries that begin. As in JavaRosa they are answers like others,
     * which set triggers off, and nothing is hidden yet: questions that do not apply get theirs too, and rules
     * read them. A field that is calculated keeps to its calculation.
     */
    begin(
        parts: readonly AnyNode[],
        starts: readonly Start[],
        isDue: (node: AnyNode) => boolean = () => true,
    ): void {
        const due = starts.flatMap((start) => this.triggers.atStart[start]);
        const all = due.length === 0 ? [] : parts.flatMap((part) => this.firstIn(part, due));
        const steps = all.filter(({ node }) => isDue(node));
        if (steps.length === 0) return;
        const cover = this.uncover(parts);
        try {
            this.carryOut(steps);
        } finally {
            cover();
        }
    }

    private firstIn(part: AnyNode, due: readonly Trigger[]): Step[] {
        const targets = new Map<string, AnyNode[]>(due.map(({ target }) => [target, []]));
        for (const field of fieldsOf(part)) {
            if (calculationOf(field) === null) targets.get(field.definition.nodeset)?.push(field);
        }
        return due.flatMap(({ target, value }) =>
            (targets.get(target) ?? []).map((node) => ({ node, value, beginning: part, turn: 1 })),
        );
    }

    /**
     * Lets rules read what does not apply in the part of the record that is `uncovered`, and takes note when one
     * reads anything else. Gives what puts an end to it.
     */
    private uncover(parts: readonly AnyNode[]): () => void {
        const { hidden } = this.host;
        const partOf = new Map(
            parts.flatMap((part) => Array.from(fieldsOf(part), (field) => [field, part] as const)),
        );
        for (const field of partOf.keys()) hidden.keep(field, hidden.valueOf(field));
        const ends = Array.from(fieldsOf(parts[0]!.root), (f) => this.uncoverField(f, partOf.get(f)));
        ends.push(askInstead((node, isRelevant) => this.applies(node as AnyNode, isRelevant)));
        return () => ends.forEach((end) => end());
    }

    private applies(node: AnyNode, isRelevant: () => boolean): boolean {
        for (let at: AnyNode | null = node; at; at = at.parent as AnyNode | null) {
            if (at === this.uncovered) return true;
        }
        this.mayBeBehind = true;
        return this.covered(isRelevant);
    }

    private uncoverField(field: AnyNode, part: AnyNode | undefined): () => void {
        const node = inside(field);
        const { getXPathValue, getChoiceName } = node;
        const isUncovered = () => part !== undefined && part === this.uncovered;
        node.getXPathValue = () => {
            if (isUncovered()) return this.uncoveredValue(field);
            this.mayBeBehind = true;
            return this.covered(getXPathValue);
        };
        if (!getChoiceName) return () => (node.getXPathValue = getXPathValue);
        node.getChoiceName = (value) => {
            const name = this.covered(() => getChoiceName.call(node, value));
            return name === null && isUncovered() ? this.uncoveredName(field, value) : name;
        };
        return () => Object.assign(node, { getXPathValue, getChoiceName });
    }

    /**
     * Reads what the engine works out by itself: whether a question applies, what its list offers. The engine keeps
     * that for as long as nothing changes, so it must not come from what is hidden.
     */
    private covered<T>(read: () => T): T {
        const { uncovered } = this;
        this.uncovered = null;
        try {
            return read();
        } finally {
            this.uncovered = uncovered;
        }
    }

    /**
     * What a rule reads while nothing is hidden. The engine does not work out calculations that do not apply, and
     * leaves such answers out of the others.
     */
    private uncoveredValue(field: AnyNode): string {
        const { hidden } = this.host;
        const rule = calculationOf(field);
        if (rule === null) return hidden.keptOf(field);
        const known = this.calculated.get(field);
        if (known !== undefined) return known;
        // In place already for a calculation that reads itself.
        const before = this.covered(() => hidden.valueOf(field));
        this.calculated.set(field, before);
        if (ONE_TIME.test(rule)) {
            this.mayBeBehind = true;
            return before;
        }
        const value = decoded(field, evaluated(field, rule).value);
        this.calculated.set(field, value);
        return value;
    }

    /** The words of a choice from a list that is narrowed down by what does not apply. */
    private uncoveredName(field: AnyNode, value: string): string | null {
        const { itemset } = (field as unknown as ListQuestion).definition.bodyElement ?? {};
        if (value === '' || !itemset) return null;
        const { evaluator, contextNode } = inside(field);
        const read = (row: AnyNode, rule: string) =>
            evaluator.evaluateString(rule, { contextNode: row }).value ?? '';
        const rows = evaluator.evaluateNodes(itemset.nodes.expression, { contextNode }).value ?? [];
        const row = rows.find((r) => read(r, itemset.value.expression) === value);
        const words = itemset.label?.chunks[0];
        if (!row || !words?.expression) return row ? value : null;
        return read(row, words.source === 'translation' ? `jr:itext(${words.expression})` : words.expression);
    }

    private setOffBy({ node: source, beginning, turn }: Omit<Step, 'value'>): Step[] {
        const triggers = this.triggers.byQuestion.get(source.definition.nodeset) ?? [];
        return triggers.flatMap(({ target, value }) => {
            const node = this.find(source, target);
            return node ? [{ node, value, beginning, turn: turn + 1 }] : [];
        });
    }

    private find(source: AnyNode, target: string): AnyNode | null {
        const { evaluator, contextNode } = inside(source);
        const path = seenFrom(source.currentState.reference, target);
        const [first, ...others] =
            alsoHidden(() => evaluator.evaluateNodes(path, { contextNode })).value ?? [];
        if (!first || !isLeaf(first)) return null;
        if (others.length === 0) return first;
        inside(first).setActionError(new Error(`${target} is in more than one entry of a repeat`));
        return null;
    }

    /** One after the other, and after each what it sets off. */
    private carryOut(steps: readonly Step[]): void {
        const left = [...steps].reverse();
        while (left.length > 0) this.host.atOnce(() => this.fillAtOnce(left));
    }

    /**
     * Writes as many as it can before the rest of the form follows: a thousand first answers would take a minute
     * if every total and check were worked out anew after each. A rule that reads such a total has to wait for it.
     */
    private fillAtOnce(left: Step[]): void {
        let hasWritten = false;
        for (let step = left.at(-1); step; step = left.at(-1)) {
            const { value, error } = this.worked(step);
            if (hasWritten && this.mayBeBehind) return;
            left.pop();
            if (value === null) {
                void this.fillWithPlace(step.node);
                continue;
            }
            inside(step.node).setActionError(error);
            left.push(...this.fill(step, value).reverse());
            hasWritten = true;
        }
    }

    /** Without a value for the place where the device is. */
    private worked({ node, value: rule, beginning }: Step): { value: string | null; error: Error | null } {
        // What a rule reads is only known while something begins.
        this.mayBeBehind = rule !== null && beginning === null;
        if (rule === null) return { value: null, error: null };
        this.calculated.clear();
        this.uncovered = beginning;
        const result = evaluated(node, rule);
        this.uncovered = null;
        return result;
    }

    private async fillWithPlace(node: AnyNode): Promise<void> {
        const place = await this.host.place();
        if (!this.host.canWrite) return;
        this.carryOut([{ node, value: `'${place}'`, beginning: null, turn: 1 }]);
        this.host.settle();
    }

    /** Gives what the new answer sets off. */
    private fill(step: Step, value: string): Step[] {
        const { node, turn } = step;
        const { hidden } = this.host;
        const before = hidden.valueOf(node);
        hidden.write(node, value);
        if (hidden.valueOf(node) === before) return [];
        if (turn < MOST_IN_TURN) return this.setOffBy(step);
        inside(node).setActionError(new Error('the triggers of the form set each other off without end'));
        return [];
    }
}
