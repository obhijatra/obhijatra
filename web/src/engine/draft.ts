// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode, AttributeNode, RepeatInstanceNode, RootNode } from '@getodk/xforms-engine';
import { isLeaf, isRepeat, write, type EngineRepeat } from './nodes';
import { escapeText, firstChild, parseXml, serialiseXml } from './xml';

/**
 * Answers to questions that do not apply at the moment. The engine leaves them out of the record, rightly, and
 * brings them back when the question applies again. A draft has to hold them too, or closing the app would lose
 * what someone typed before changing an earlier answer.
 */
export class HiddenAnswers {
    private readonly kept = new WeakMap<AnyNode, string>();

    keep(node: AnyNode, value: string): void {
        this.kept.set(node, value);
    }

    valueOf(node: AnyNode): string {
        if (!isLeaf(node)) return '';
        if (node.currentState.relevant) return node.currentState.instanceValue;
        // What the node started with: the form's own value, or the one in the draft it was opened from.
        const { instanceNode } = node as unknown as { instanceNode?: { value?: string } | null };
        return this.kept.get(node) ?? instanceNode?.value ?? '';
    }
}

function nameOf(node: AnyNode): string {
    const { qualifiedName } = node.definition as unknown as { qualifiedName: { getPrefixedName(): string } };
    return qualifiedName.getPrefixedName();
}

function attributesOf(node: AnyNode): string {
    return node.currentState.attributes.map((a: AttributeNode) => a.instanceState.instanceXML).join('');
}

/**
 * The record as a draft: all answers, hidden ones included. What is in it for a question that does not apply is
 * only for opening the draft again; the record that is sent is made by the engine.
 */
class DraftWriter {
    constructor(private readonly hidden: HiddenAnswers) {}

    children(nodes: readonly AnyNode[]): string {
        let xml = '';
        for (const node of nodes) xml += this.node(node);
        return xml;
    }

    private node(node: AnyNode): string {
        const { relevant } = node.currentState;
        if (isLeaf(node)) {
            const value = this.hidden.valueOf(node);
            if (relevant) this.hidden.keep(node, value);
            else if (value === '') return '';
            return this.element(node, escapeText(value));
        }
        if (isRepeat(node)) return this.repeat(node.currentState.children, relevant);
        const inside = this.children((node.currentState.children ?? []) as readonly AnyNode[]);
        return relevant || inside !== '' ? this.element(node, inside) : '';
    }

    private repeat(instances: readonly RepeatInstanceNode[], relevant: boolean): string {
        const written = instances.map((i) => this.children(i.currentState.children));
        if (!relevant && written.every((w) => w === '')) return '';
        return instances.map((instance, i) => this.element(instance, written[i] ?? '')).join('');
    }

    private element(node: AnyNode, inside: string): string {
        const name = nameOf(node);
        return `<${name}${attributesOf(node)}>${inside}</${name}>`;
    }
}

export function draftXml(root: RootNode, openingTag: string, hidden: HiddenAnswers): string {
    const inside = new DraftWriter(hidden).children(root.currentState.children);
    return `${openingTag}${inside}</${nameOf(root)}>`;
}

/** The start tag of the record with its names and namespaces, which stay the same while it is open. */
export function openingTagOf(root: RootNode): string {
    const tag = /^<[^>]*>/.exec(root.instanceState.instanceXML)?.[0] ?? '';
    return tag.endsWith('/>') ? `${tag.slice(0, -2)}>` : tag;
}

/** What a record says about itself, whatever prefix its `meta` has. */
export function metaIn(xml: string, name: 'instanceID' | 'deprecatedID'): string | null {
    const meta = firstChild(parseXml(xml, { malformed: 'record_not_xml' }).documentElement, 'meta');
    return (meta && firstChild(meta, name)?.textContent?.trim()) || null;
}

/**
 * Adds the ID of the record that this one takes the place of. The engine does so when a finished record is
 * changed, but not when a draft of the change is opened again, nor when the record writes `meta` with another
 * prefix than the form. Without it the server would take the change for a new record.
 */
export function withDeprecatedId(xml: string, id: string): string {
    const doc = parseXml(xml, { malformed: 'record_not_xml' });
    const meta = firstChild(doc.documentElement, 'meta');
    const instanceId = meta && firstChild(meta, 'instanceID');
    if (!instanceId || firstChild(meta, 'deprecatedID')) return xml;
    const name = instanceId.prefix ? `${instanceId.prefix}:deprecatedID` : 'deprecatedID';
    const deprecatedId = doc.createElementNS(instanceId.namespaceURI, name);
    deprecatedId.textContent = id;
    instanceId.after(deprecatedId);
    return serialiseXml(doc);
}

/** The answers of one entry of a repeat, taken before it is removed. */
export interface EntryCopy {
    /** Whether a person had answered anything in it. */
    readonly answered: boolean;
    readonly values: ReadonlyMap<string, string>;
    readonly repeats: ReadonlyMap<string, readonly EntryCopy[]>;
}

/** Calculations that give something else each time, so that the earlier result has to be put back as well. */
const ONE_TIME = /\b(?:once|uuid|random|now|today)\s*\(/;

function calculationOf(node: AnyNode): string | null {
    const { bind } = node.definition as unknown as { bind: { calculate: { expression: string } | null } };
    return bind.calculate?.expression ?? null;
}

function walk(node: AnyNode, visit: (node: AnyNode) => void): void {
    for (const child of (node.currentState.children ?? []) as readonly AnyNode[]) {
        visit(child);
        if (child.nodeType === 'group') walk(child, visit);
    }
}

export function copyEntry(instance: RepeatInstanceNode, hidden: HiddenAnswers): EntryCopy {
    const values = new Map<string, string>();
    const repeats = new Map<string, readonly EntryCopy[]>();
    let answered = false;
    walk(instance, (node) => {
        const ref = node.definition.nodeset;
        if (isRepeat(node)) {
            const copies = node.currentState.children.map((c) => copyEntry(c, hidden));
            repeats.set(ref, copies);
            answered ||= copies.some((c) => c.answered);
        } else if (isLeaf(node)) {
            const calculation = calculationOf(node);
            if (calculation !== null && !ONE_TIME.test(calculation)) return;
            const value = hidden.valueOf(node);
            values.set(ref, value);
            answered ||= value !== '' && !['model-value', 'note'].includes(node.nodeType);
        }
    });
    return { answered, values, repeats };
}

function setCount(repeat: EngineRepeat, wanted: number): void {
    const have = repeat.currentState.children.length;
    if (wanted > have) repeat.addInstances(have - 1, wanted - have);
    if (wanted < have) repeat.removeInstances(wanted, have - wanted);
}

export function pasteEntry(instance: RepeatInstanceNode, copy: EntryCopy, hidden: HiddenAnswers): void {
    // Twice, because an answer from a list is only taken once the answer that filters the list is there.
    for (const _ of [1, 2]) {
        walk(instance, (node) => {
            const value = copy.values.get(node.definition.nodeset);
            if (value === undefined || !isLeaf(node) || hidden.valueOf(node) === value) return;
            hidden.keep(node, value);
            write(node, value);
        });
    }
    walk(instance, (node) => {
        const entries = copy.repeats.get(node.definition.nodeset);
        if (!entries || !isRepeat(node) || node.nodeType !== 'repeat-range:uncontrolled') return;
        setCount(node, entries.length);
        node.currentState.children.forEach((child, i) => pasteEntry(child, entries[i] as EntryCopy, hidden));
    });
}
