// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode, AttributeNode, RepeatInstanceNode, RootNode } from '@getodk/xforms-engine';
import { shallowReactive } from 'vue';
import { composed } from '@/lib/search';
import { randomId } from '@/lib/uuid';
import {
    calculationOf,
    decoded,
    fieldsOf,
    isLeaf,
    isRepeat,
    leavesOf,
    preloadOf,
    startOf,
    valueNow,
    write,
    type EngineRepeat,
} from './nodes';
import { givenTo, isFromList, isRuledOut, notOffered, type Narrowing, type Offers } from './offers';
import { childElements, escapeText, firstChild, metaIn, parseXml, serialiseXml } from './xml';

/**
 * Answers to questions that do not apply at the moment. The engine leaves them out of the record, rightly, and
 * brings them back when the question applies again. A draft has to hold them too, or closing the app would lose
 * what someone typed before changing an earlier answer.
 */
export class HiddenAnswers {
    private readonly kept = new WeakMap<AnyNode, string>();
    /** What was there before a person came to it. */
    private readonly first = new WeakMap<AnyNode, string>();

    keep(node: AnyNode, value: string): void {
        this.kept.set(node, value);
    }

    write(node: AnyNode, value: string): void {
        this.keep(node, decoded(node, value));
        write(node, value);
    }

    /** What was kept last, also while the question applies or its list does not have it. */
    keptOf(node: AnyNode): string {
        return this.kept.get(node) ?? '';
    }

    valueOf(node: AnyNode): string {
        return isLeaf(node) ? (valueNow(node) ?? this.kept.get(node) ?? startOf(node)) : '';
    }

    /**
     * For a record or an entry that begins. The engine puts these in only when a record begins, not in an entry that
     * is added, and tells them only where the question applies.
     */
    keepPreloads(parent: AnyNode): void {
        for (const node of leavesOf(parent)) {
            const value = this.valueOf(node) === startOf(node) ? preloadOf(node) : null;
            if (value) this.write(node, value);
        }
    }

    /** For a record or an entry that has just begun, or has come back as it began. */
    keepFirst(parent: AnyNode): void {
        for (const node of fieldsOf(parent)) {
            const value = this.valueOf(node);
            this.keep(node, value);
            this.first.set(node, value);
        }
    }

    /** Whether a person has given this answer, as far as that is known: a draft does not say. */
    isAnswer(node: AnyNode): boolean {
        return this.valueOf(node) !== (this.first.get(node) ?? '');
    }
}

function nameOf(node: AnyNode): string {
    const { qualifiedName } = node.definition as unknown as { qualifiedName: { getPrefixedName(): string } };
    return qualifiedName.getPrefixedName();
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
        // Also what its list lacks at the moment, as the engine does.
        const given = isFromList(node) ? givenTo(node) : '';
        if (node.currentState.relevant) this.hidden.keep(node, given || value);
        return this.element(node, escapeText(value));
    }

    private element(node: AnyNode, inside: string): string {
        const name = nameOf(node);
        const attributes = node.currentState.attributes.map((a: AttributeNode) => this.attribute(a));
        return `<${name}${attributes.join('')}>${inside}</${name}>`;
    }

    private attribute(node: AttributeNode): string {
        return ` ${nameOf(node)}="${escapeText(this.hidden.valueOf(node)).replaceAll('"', '&quot;')}"`;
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

/** The record as text is kept: the engine takes letters such as য় apart when it writes them. */
export const recordXml = (root: RootNode): string => composed(root.instanceState.instanceXML);

/** The start tag of the record with its names and namespaces, which stay the same while it is open. */
export function openingTagOf(root: RootNode): string {
    const tag = /^<[^>]*>/.exec(recordXml(root))?.[0] ?? '';
    return tag.endsWith('/>') ? `${tag.slice(0, -2)}>` : tag;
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
    if (!instanceId) return xml;
    const [own, ...more] = childElements(meta, 'deprecatedID');
    if (own) {
        // The form has one of its own, and the engine adds another where the record had none.
        if (own.textContent === id && more.length === 0) return xml;
        own.textContent = id;
        for (const other of more) other.remove();
        return serialiseXml(doc);
    }
    const name = instanceId.prefix ? `${instanceId.prefix}:deprecatedID` : 'deprecatedID';
    const deprecatedId = doc.createElementNS(instanceId.namespaceURI, name);
    deprecatedId.textContent = id;
    instanceId.after(deprecatedId);
    return serialiseXml(doc);
}

/**
 * An earlier version of this app gave some drafts of corrections the ID of the record that they take the place of,
 * and some drafts none.
 */
export function withOwnId(xml: string, instead = `uuid:${randomId()}`): string {
    const own = metaIn(xml, 'instanceID');
    if (own !== null && own !== metaIn(xml, 'deprecatedID')) return xml;
    const doc = parseXml(xml);
    const meta = firstChild(doc.documentElement, 'meta');
    const id = meta && firstChild(meta, 'instanceID');
    if (id) id.textContent = instead;
    return serialiseXml(doc);
}

/** The answers of one entry of a repeat, taken before it is removed. A draft holds it as it is, as JSON. */
export interface EntryCopy {
    /** Whether a person had answered anything in it. */
    readonly answered: boolean;
    /** The rest by the field of the question or the repeat. */
    readonly values: Readonly<Record<string, string>>;
    /** Whole answers of which a list lacks something at the moment. It is there again when the list has it. */
    readonly dropped?: Readonly<Record<string, string>>;
    /** What a question from a list offered although the list no longer had it. */
    readonly gone: Readonly<Record<string, readonly string[]>>;
    /** The answers that narrowed the lists of these questions down. */
    readonly narrowed: Readonly<Record<string, Narrowing>>;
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
export const ONE_TIME = /\b(?:once|uuid|random|now|today)\s*\(/;

/** What the form fills in where no person can answer. */
const NO_ANSWERS = new Set(['model-value', 'note', 'attribute']);

/** Everything in an entry, with the attributes, but not what is within its own repeats. */
function walk(node: AnyNode, visit: (node: AnyNode) => void): void {
    for (const child of (node.currentState.children ?? []) as readonly AnyNode[]) {
        visit(child);
        for (const attribute of child.currentState.attributes) visit(attribute);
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
        const dropped: Record<string, string> = {};
        const gone: Record<string, readonly string[]> = {};
        const narrowed: Record<string, Narrowing> = {};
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
                values[ref] = this.hidden.valueOf(node);
                answered ||= !NO_ANSWERS.has(node.nodeType) && this.hidden.isAnswer(node);
                if (!isFromList(node)) return;
                const given = givenTo(node);
                if (given !== '' && given !== values[ref]) dropped[ref] = given;
                const offered = this.offers.of(node);
                if (offered.length > 0) gone[ref] = offered;
                narrowed[ref] = this.offers.narrowingOf(node);
            }
        });
        return { answered, values, dropped, gone, narrowed, repeats, aside };
    }

    /** Makes an entry like the copy, after the first `at` ones. */
    put(repeat: EngineRepeat, at: number, copy: EntryCopy): void {
        this.offers.take((_, field) => {
            const values = copy.gone[field];
            return values && { values, narrowed: copy.narrowed[field] };
        });
        repeat.addInstances(at - 1, 1);
        this.offers.settle();
        const entry = repeat.currentState.children[at] as RepeatInstanceNode;
        this.fill(entry, copy);
        const gone = this.goneSince(entry, copy);
        if (Object.keys(gone).length > 0) {
            // Only a question that is made anew can offer more than its list has.
            repeat.removeInstances(at, 1);
            this.put(repeat, at, { ...copy, gone: { ...copy.gone, ...gone } });
        } else if (!copy.answered) this.hidden.keepFirst(entry);
    }

    /** What the copy holds and a list lacks, though no answer rules it out: a newer list may have come. */
    private goneSince(entry: RepeatInstanceNode, copy: EntryCopy): EntryCopy['gone'] {
        const gone: Record<string, readonly string[]> = {};
        walk(entry, (node) => {
            const ref = node.definition.nodeset;
            const value = copy.values[ref] ?? '';
            if (!isFromList(node) || !node.currentState.relevant || this.hidden.valueOf(node) === value)
                return;
            if (isRuledOut(copy.narrowed[ref] ?? [], this.offers.narrowingOf(node))) return;
            const known = copy.gone[ref] ?? [];
            const more = notOffered(node, value).filter((v) => !known.includes(v));
            if (more.length > 0) gone[ref] = [...known, ...more];
        });
        return gone;
    }

    private fill(instance: RepeatInstanceNode, copy: EntryCopy): void {
        // Twice, because an answer from a list is only taken once the answer that filters the list is there.
        for (const _ of [1, 2]) {
            walk(instance, (node) => {
                const ref = node.definition.nodeset;
                const value = copy.dropped?.[ref] ?? copy.values[ref];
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
