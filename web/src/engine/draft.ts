// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode, AttributeNode, RepeatInstanceNode, RootNode } from '@getodk/xforms-engine';
import { shallowReactive } from 'vue';
import { isLeaf, isRepeat, startOf, write, type EngineRepeat } from './nodes';
import type { Offers } from './offers';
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

    write(node: AnyNode, value: string): void {
        this.keep(node, value);
        write(node, value);
    }

    valueOf(node: AnyNode): string {
        if (!isLeaf(node)) return '';
        if (node.currentState.relevant) return node.currentState.instanceValue;
        return this.kept.get(node) ?? startOf(node);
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
 * The record as a draft: every field, also those that do not apply. A field that is left out would get the form's
 * own first answer when the draft is opened. The record that is sent is made by the engine.
 */
class DraftWriter {
    constructor(private readonly hidden: HiddenAnswers) {}

    children(nodes: readonly AnyNode[]): string {
        return nodes.map((node) => this.node(node)).join('');
    }

    private node(node: AnyNode): string {
        const children = (node.currentState.children ?? []) as readonly AnyNode[];
        if (isRepeat(node)) return this.children(children);
        if (!isLeaf(node)) return this.element(node, this.children(children));
        const value = this.hidden.valueOf(node);
        if (node.currentState.relevant) this.hidden.keep(node, value);
        return this.element(node, escapeText(value));
    }

    private element(node: AnyNode, inside: string): string {
        const name = nameOf(node);
        return `<${name}${attributesOf(node)}>${inside}</${name}>`;
    }
}

export function draftXml(
    root: RootNode,
    openingTag: string,
    hidden: HiddenAnswers,
    aside: EntriesAside,
): string {
    const inside = new DraftWriter(hidden).children(root.currentState.children);
    return `${openingTag}${inside}${asideXml(aside)}</${nameOf(root)}>`;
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

/** The answers of one entry of a repeat, taken before it is removed. A draft holds it as it is, as JSON. */
export interface EntryCopy {
    /** Whether a person had answered anything in it. */
    readonly answered: boolean;
    /** The rest by the field of the question or the repeat. */
    readonly values: Readonly<Record<string, string>>;
    /** What a question from a list offered although the list no longer had it. */
    readonly gone: Readonly<Record<string, readonly string[]>>;
    readonly repeats: Readonly<Record<string, readonly EntryCopy[]>>;
    readonly aside: Readonly<Record<string, readonly EntryCopy[]>>;
}

/** Entries that were set aside because a number went down, by the path of their repeat. */
export type EntriesAside = Readonly<Record<string, readonly EntryCopy[]>>;

const DRAFT = 'urn:obhijatra:draft';

function asideXml(aside: EntriesAside): string {
    if (Object.keys(aside).length === 0) return '';
    return `<aside xmlns="${DRAFT}">${escapeText(JSON.stringify(aside))}</aside>`;
}

/** A draft without what is no part of the record, and that part. */
export function takeAside(xml: string): { xml: string; aside: EntriesAside } {
    const doc = xml.includes(DRAFT) ? parseXml(xml, { malformed: 'record_not_xml' }) : null;
    const [element] = Array.from(doc?.getElementsByTagNameNS(DRAFT, 'aside') ?? []);
    if (!doc || !element) return { xml, aside: {} };
    element.remove();
    return { xml: serialiseXml(doc), aside: JSON.parse(element.textContent ?? '') as EntriesAside };
}

/** Everything that these entries hold, the names of their files among it. */
export function* valuesIn(copies: Iterable<EntryCopy>): Generator<string> {
    for (const { values, repeats, aside } of copies) {
        yield* Object.values(values);
        for (const inner of [...Object.values(repeats), ...Object.values(aside)]) yield* valuesIn(inner);
    }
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

function* repeatsIn(parent: AnyNode): Generator<EngineRepeat> {
    for (const child of (parent.currentState.children ?? []) as readonly AnyNode[]) {
        if (isRepeat(child)) yield child as EngineRepeat;
        if (!isLeaf(child)) yield* repeatsIn(child);
    }
}

/** Copies entries of a repeat, puts the copies back, and keeps those that are set aside. */
export class EntryCopies {
    private readonly aside = shallowReactive(new Map<string, readonly EntryCopy[]>());

    constructor(
        private readonly hidden: HiddenAnswers,
        private readonly offers: Offers,
    ) {}

    asideFrom(repeat: EngineRepeat): readonly EntryCopy[] {
        return this.aside.get(repeat.nodeId) ?? [];
    }

    setAside(repeat: EngineRepeat, copies: readonly EntryCopy[]): void {
        this.aside.set(repeat.nodeId, copies);
    }

    /** All that is set aside in the record at this moment. */
    allAside(root: RootNode): EntriesAside {
        const kept = Array.from(
            repeatsIn(root),
            (r) => [r.currentState.reference, this.asideFrom(r)] as const,
        );
        return Object.fromEntries(kept.filter(([, copies]) => copies.length > 0));
    }

    /** For a draft that is opened again. */
    bringBack(root: RootNode, aside: EntriesAside): void {
        for (const repeat of repeatsIn(root)) {
            const copies = aside[repeat.currentState.reference];
            if (copies) this.setAside(repeat, copies);
        }
    }

    copy(instance: RepeatInstanceNode): EntryCopy {
        const values: Record<string, string> = {};
        const gone: Record<string, readonly string[]> = {};
        const repeats: Record<string, readonly EntryCopy[]> = {};
        const aside: Record<string, readonly EntryCopy[]> = {};
        let answered = false;
        walk(instance, (node) => {
            const ref = node.definition.nodeset;
            if (isRepeat(node)) {
                repeats[ref] = node.currentState.children.map((c) => this.copy(c));
                aside[ref] = this.asideFrom(node as EngineRepeat);
                answered ||= [...repeats[ref], ...aside[ref]].some((c) => c.answered);
            } else if (isLeaf(node)) {
                const calculation = calculationOf(node);
                if (calculation !== null && !ONE_TIME.test(calculation)) return;
                const value = this.hidden.valueOf(node);
                values[ref] = value;
                const offered = this.offers.of(node);
                if (offered.length > 0) gone[ref] = offered;
                answered ||= value !== '' && !['model-value', 'note'].includes(node.nodeType);
            }
        });
        return { answered, values, gone, repeats, aside };
    }

    /** Makes an entry like the copy, after the first `at` ones. */
    put(repeat: EngineRepeat, at: number, copy: EntryCopy): void {
        this.offers.take((_, field) => copy.gone[field]);
        repeat.addInstances(at - 1, 1);
        this.offers.take(null);
        this.fill(repeat.currentState.children[at] as RepeatInstanceNode, copy);
    }

    private fill(instance: RepeatInstanceNode, copy: EntryCopy): void {
        // Twice, because an answer from a list is only taken once the answer that filters the list is there.
        for (const _ of [1, 2]) {
            walk(instance, (node) => {
                const value = copy.values[node.definition.nodeset];
                if (value === undefined || !isLeaf(node) || this.hidden.valueOf(node) === value) return;
                this.hidden.write(node, value);
            });
        }
        walk(instance, (node) => {
            const ref = node.definition.nodeset;
            const copies = copy.repeats[ref];
            if (!copies || !isRepeat(node) || node.nodeType !== 'repeat-range:uncontrolled') return;
            node.removeInstances(0, node.currentState.children.length);
            copies.forEach((inner, i) => this.put(node, i, inner));
            this.setAside(node, copy.aside[ref] ?? []);
        });
    }
}
