// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode } from '@getodk/xforms-engine';
import type { HiddenAnswers } from './draft';
import { CONTROLS } from './layout';
import { isLeaf, leavesOf, startOf } from './nodes';
import { ODK, XFORMS } from './xml';
import { seenFrom } from './xpath';

/** One thing that happens when a question gets another answer: `xforms-value-changed` in the form. */
export interface Trigger {
    /** The field that is filled in. */
    readonly target: string;
    /** The expression that says with what; null for the place where the device is. */
    readonly value: string | null;
}

export interface Triggers {
    /** By the field of the question that sets them off. */
    readonly byQuestion: ReadonlyMap<string, readonly Trigger[]>;
    /** Questions with triggers that the form fills in by itself when a record or an entry of a repeat begins. */
    readonly atStart: ReadonlySet<string>;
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
 * Takes the triggers out of the form's questions. The engine sets them off whenever a value changes, also when a
 * question goes away or comes back, and so writes over what a person has corrected. The session sets them off
 * instead, when an answer is given.
 */
export function takeTriggers(doc: Document, targetOf: (action: Element) => string): Triggers {
    const byQuestion = new Map<string, Trigger[]>();
    const atStart = new Set<string>();
    for (const action of Array.from(doc.getElementsByTagName('*')).filter(isAction)) {
        const control = action.parentElement;
        const events = eventsOf(action);
        if (!control || !CONTROLS.has(control.localName) || !events.includes(CHANGED)) {
            atStart.add(targetOf(action));
            continue;
        }
        const source = control.getAttribute('ref')?.trim() ?? '';
        const trigger = { target: targetOf(action), value: valueOf(action) };
        byQuestion.set(source, [...(byQuestion.get(source) ?? []), trigger]);
        const others = events.filter((e) => e !== CHANGED);
        if (others.length === 0) action.remove();
        else action.setAttribute('event', others.join(' '));
    }
    return { byQuestion, atStart: new Set(Array.from(atStart).filter((ref) => byQuestion.has(ref))) };
}

/** What the engine's nodes can do and its own types do not say. */
interface Fillable {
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

export interface TriggerHost {
    readonly canWrite: boolean;
    readonly hidden: HiddenAnswers;
    /** The place where the device is, as a record writes it; empty when it cannot be had. */
    place(): Promise<string>;
    settle(): void;
}

/** Carries out the triggers of one record. */
export class TriggerRunner {
    constructor(
        private readonly triggers: Triggers,
        private readonly host: TriggerHost,
    ) {}

    /** For a question that has just been given another answer. */
    run(source: AnyNode, turn = 1): void {
        for (const { target, value } of this.triggers.byQuestion.get(source.definition.nodeset) ?? []) {
            const node = this.find(source, target);
            if (!node) continue;
            if (value === null) void this.fillWithPlace(node);
            else this.fill(node, this.worked(node, value), turn);
        }
    }

    /** As in JavaRosa, what the form fills in by itself when a record or an entry begins is an answer too. */
    begin(parent: AnyNode): void {
        if (this.triggers.atStart.size === 0) return;
        for (const node of leavesOf(parent)) {
            const { relevant, instanceValue } = node.currentState;
            if (!relevant || !this.triggers.atStart.has(node.definition.nodeset)) continue;
            if (instanceValue !== startOf(node)) this.run(node);
        }
    }

    private find(source: AnyNode, target: string): AnyNode | null {
        const { evaluator, contextNode } = inside(source);
        const path = seenFrom(source.currentState.reference, target);
        const [first, ...others] = evaluator.evaluateNodes(path, { contextNode }).value ?? [];
        if (!first || !isLeaf(first)) return null;
        if (others.length === 0) return first;
        inside(first).setActionError(new Error(`${target} is in more than one entry of a repeat`));
        return null;
    }

    private worked(target: AnyNode, rule: string): string {
        const { evaluator, contextNode } = inside(target);
        const { value, error } = evaluator.evaluateString(rule, { contextNode });
        inside(target).setActionError(error);
        return value ?? '';
    }

    private async fillWithPlace(target: AnyNode): Promise<void> {
        const place = await this.host.place();
        if (!this.host.canWrite) return;
        this.fill(target, place, 1);
        this.host.settle();
    }

    private fill(target: AnyNode, value: string, turn: number): void {
        const { hidden } = this.host;
        const before = hidden.valueOf(target);
        hidden.write(target, value);
        if (hidden.valueOf(target) === before) return;
        if (turn < MOST_IN_TURN) this.run(target, turn + 1);
        else
            inside(target).setActionError(
                new Error('the triggers of the form set each other off without end'),
            );
    }
}
