// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type {
    AnyNode,
    AnyViolation,
    GroupNode,
    RankNode,
    RepeatInstanceNode,
    RepeatRangeNode,
    RepeatRangeUncontrolledNode,
    RootNode,
    SelectItem,
    SelectNode,
    RangeNode,
} from '@getodk/xforms-engine';
import { markRaw, shallowRef } from 'vue';
import { decode, encode, isWritten, Refused } from './answers';
import { FormError } from './errors';
import { fileElsewhere, type FileStore } from './files';
import type { ControlFacts, LayoutItem } from './layout';
import { GONE } from './offers';
import type {
    AnswerInput,
    Answers,
    AnyFormNode,
    Choice,
    FormNode,
    Group,
    Media,
    Note,
    ParentNode,
    Problem,
    Question,
    QuestionOf,
    QuestionStatus,
    QuestionType,
    Repeat,
    RepeatInstance,
    SessionFile,
    Settings,
    Text,
} from './types';
import { fileName, guidanceOf, mediaOf, NO_MEDIA, plainText, textOf } from './text';

export type EngineRepeat = RepeatRangeUncontrolledNode;
type EngineParent = RootNode | GroupNode | RepeatInstanceNode;
type EngineLeaf = Extract<AnyNode, { currentState: { instanceValue: string } }>;

/** Every value node can take a value as the record writes it, though the engine's own types do not say so. */
export interface Writable {
    setEncodedValue(value: string, evenIfReadonly?: boolean): void;
}

export function isLeaf(node: AnyNode): node is EngineLeaf {
    return 'setEncodedValue' in node;
}

/** Such as the ID of a row that an entry makes. */
export function isAttribute(node: AnyNode): boolean {
    return node.nodeType === 'attribute';
}

export function isRepeat(node: AnyNode): node is RepeatRangeNode {
    return node.nodeType.startsWith('repeat-range');
}

export function write(node: AnyNode, value: string): void {
    (node as unknown as Writable).setEncodedValue(value, true);
}

/**
 * What a field holds at this moment, null while it does not apply. `currentState`, which the screens follow, knows
 * it only when a change is over with all that comes of it.
 */
export function valueNow(node: AnyNode): string | null {
    const { isRelevant, getInstanceValue } = node as unknown as {
        isRelevant(): boolean;
        getInstanceValue(): string;
    };
    return isRelevant() ? getInstanceValue() : null;
}

/** Every field in this part of the record that holds a value, in all entries. */
export function* leavesOf(parent: AnyNode): Generator<EngineLeaf> {
    for (const child of (parent.currentState.children ?? []) as readonly AnyNode[]) {
        if (isLeaf(child)) yield child;
        else yield* leavesOf(child);
    }
}

/** The same with the attributes that a form writes to. */
export function* fieldsOf(parent: AnyNode): Generator<EngineLeaf> {
    for (const child of (parent.currentState.children ?? []) as readonly AnyNode[]) {
        yield* child.currentState.attributes as readonly AnyNode[] as readonly EngineLeaf[];
        if (isLeaf(child)) yield child;
        else yield* fieldsOf(child);
    }
}

interface Bind {
    readonly calculate: { readonly expression: string } | null;
    readonly preload: { readonly event: string; getValue(node: AnyNode): string | undefined } | null;
}

function bindOf(node: AnyNode): Bind {
    return (node.definition as unknown as { bind: Bind }).bind;
}

/** The rule that works this field out, if one does. */
export function calculationOf(node: AnyNode): string | null {
    return bindOf(node).calculate?.expression ?? null;
}

/** What the device puts into this field when a record begins, such as the day or its own ID. */
export function preloadOf(node: AnyNode): string | null {
    const { preload } = bindOf(node);
    return preload?.event === 'odk-instance-first-load' ? (preload.getValue(node) ?? null) : null;
}

/** A value as a field of this kind writes it, such as 5.0 for the number 5 where there can be decimals. */
export function decoded(node: AnyNode, text: string): string {
    return (node as unknown as { decodeInstanceValue(text: string): string }).decodeInstanceValue(text);
}

/** What a field held when it was made: from the record or draft that was opened, or the form's own value. */
export function startOf(node: AnyNode): string {
    const { instanceNode, definition } = node as unknown as {
        readonly instanceNode: { readonly value?: string } | null;
        readonly definition: { readonly template?: { readonly value?: string } };
    };
    return decoded(node, instanceNode?.value ?? definition.template?.value ?? '');
}

/** Whether the record that was opened does not have this group: it did not apply. */
export function isLeftOut(group: AnyNode | null): boolean {
    return (group as unknown as { readonly instanceNode: object | null } | null)?.instanceNode === null;
}

/** A part of the record that the form has in it, as the engine keeps it. */
interface FormElement {
    readonly nodeset: string;
    readonly childElements: readonly FormElement[];
    readonly value: string | null;
}

interface RepeatDefinition {
    readonly nodeset: string;
    readonly template: FormElement;
    readonly model: { readonly instance: { readonly root: FormElement } };
    omitTemplate(entries: readonly FormElement[]): readonly FormElement[];
}

/** The entries of a repeat that stand in the form, among other elements. */
function entriesIn(elements: readonly FormElement[], repeat: RepeatRangeNode): readonly FormElement[] {
    const definition = repeat.definition as unknown as RepeatDefinition;
    return definition.omitTemplate(elements.filter((e) => e.nodeset === definition.nodeset));
}

type WriteField = (field: AnyNode, value: string) => void;

/** Goes through nodes and elements side by side. The entries of a repeat all have the same path. */
function copyInto(
    nodes: readonly AnyNode[],
    elements: readonly FormElement[],
    write: WriteField,
    isWithRepeats = true,
): void {
    nodes.forEach((node, i) => {
        if (isRepeat(node)) {
            if (!isWithRepeats) return;
            const entries = entriesIn(elements, node);
            const there = node.currentState.children.length;
            if (node.nodeType === 'repeat-range:uncontrolled' && there < entries.length)
                node.addInstances(there - 1, entries.length - there);
            copyInto(node.currentState.children, entries, write);
            return;
        }
        const { nodeset } = node.definition;
        const before = nodes.slice(0, i).filter((n) => n.definition.nodeset === nodeset).length;
        const element = elements.filter((e) => e.nodeset === nodeset)[before];
        if (!element) return;
        if (!isLeaf(node))
            copyInto(node.currentState.children ?? [], element.childElements, write, isWithRepeats);
        else if (element.value && calculationOf(node) === null) write(node, element.value);
    });
}

/**
 * What stands in the form at the place of a node, also within one of several entries that it has there. Entries that
 * somebody added are made like the example.
 */
function elementOf(node: AnyNode, root: FormElement): FormElement | undefined {
    if (node.nodeType === 'root') return root;
    const parent = node.parent as AnyNode;
    if (!isRepeat(parent)) {
        const { nodeset } = node.definition;
        return elementOf(parent, root)?.childElements.find((e) => e.nodeset === nodeset);
    }
    const around = elementOf(parent.parent, root)?.childElements ?? [];
    const at = (parent.currentState.children as readonly AnyNode[]).indexOf(node);
    return entriesIn(around, parent)[at] ?? (parent.definition as unknown as RepeatDefinition).template;
}

const inForm = (node: AnyNode): readonly FormElement[] =>
    elementOf(node, (node.definition as unknown as RepeatDefinition).model.instance.root)?.childElements ??
    [];

/** Writes what the form itself has in the fields of a group, but not in its repeats. */
export function copyFields(group: AnyNode, write: WriteField): void {
    copyInto(group.currentState.children ?? [], inForm(group), write, false);
}

/** Makes the entries that the form itself has in a repeat, with what it has in them. */
export function copyEntries(repeat: EngineRepeat, write: WriteField): void {
    copyInto([repeat], inForm(repeat.parent), write);
}

/** What the nodes of a session need from it. */
export interface NodeHost {
    readonly files: FileStore;
    readonly canWrite: boolean;
    readonly language: string;
    formFile(name: string): Promise<Blob>;
    changed(question: Question, value: string): void;
    addInstance(repeat: RepeatNode, at: number): void;
    removeInstance(repeat: RepeatNode, instance: InstanceNode): () => RepeatInstance;
    setAside(node: EngineRepeat): number;
}

/** The engine's nodes by their place in the form, from one entry of a repeat outwards. */
export class Scope {
    private readonly nodes = new Map<string, AnyNode>();

    constructor(
        top: EngineParent,
        private readonly outer: Scope | null,
    ) {
        this.collect(top);
    }

    private collect(parent: EngineParent): void {
        for (const child of parent.currentState.children) {
            this.nodes.set(child.definition.nodeset, child);
            if (child.nodeType === 'group') this.collect(child);
        }
    }

    get(ref: string): AnyNode | null {
        return this.nodes.get(ref) ?? this.outer?.get(ref) ?? null;
    }
}

let unnamed = 0;

abstract class Base {
    abstract readonly kind: AnyFormNode['kind'];
    readonly id: string;

    protected constructor(
        protected readonly host: NodeHost,
        readonly engineNode: AnyNode | null,
        readonly item: LayoutItem,
        readonly parent: ParentNode | null,
    ) {
        this.id = engineNode?.nodeId ?? `block:${++unnamed}`;
        // These objects read the engine's state, which is reactive already; Vue must not wrap them as well.
        markRaw(this);
    }

    get path(): string {
        return this.engineNode?.currentState.reference ?? '';
    }

    get field(): string {
        return (this.item.ref ?? '').split('/').slice(2).join('/');
    }

    get appearance() {
        return this.item.appearance;
    }

    get label(): Text | null {
        const { ownLabel } = this.item;
        if (this.engineNode) return textOf(this.engineNode.currentState.label);
        if (ownLabel === null) return null;
        return plainText(typeof ownLabel === 'string' ? ownLabel : (ownLabel.get(this.host.language) ?? ''));
    }

    get media(): Media {
        return this.engineNode ? mediaOf(this.engineNode.currentState.label) : NO_MEDIA;
    }

    get relevant(): boolean {
        return this.engineNode?.currentState.relevant ?? this.parent?.relevant ?? true;
    }

    get visible(): boolean {
        return this.relevant;
    }
}

export class GroupBlock extends Base implements Group {
    readonly kind = 'group';
    children: readonly FormNode[] = [];

    constructor(host: NodeHost, node: AnyNode | null, item: LayoutItem, parent: ParentNode | null) {
        super(host, node, item, parent);
    }

    override get path(): string {
        return this.engineNode ? super.path : (this.children[0]?.path ?? '');
    }

    override get visible(): boolean {
        return this.relevant && this.children.some((c) => c.visible);
    }
}

export class RepeatNode extends Base implements Repeat {
    readonly kind = 'repeat';
    private seen: readonly RepeatInstanceNode[] = [];
    private wrapped: readonly InstanceNode[] = [];
    private readonly known = new WeakMap<RepeatInstanceNode, InstanceNode>();

    constructor(
        host: NodeHost,
        readonly engineRepeat: EngineRepeat,
        item: LayoutItem,
        parent: ParentNode | null,
        /** The field that says how many entries there are, if one does. */
        readonly countNode: AnyNode | null,
        private readonly wrap: (repeat: RepeatNode, node: RepeatInstanceNode) => InstanceNode,
    ) {
        super(host, engineRepeat, item, parent);
    }

    get instances(): readonly InstanceNode[] {
        const { children } = this.engineRepeat.currentState;
        const same = children.length === this.seen.length && children.every((c, i) => c === this.seen[i]);
        if (!same) {
            this.seen = Array.from(children);
            this.wrapped = this.seen.map((child) => {
                const instance = this.known.get(child) ?? this.wrap(this, child);
                this.known.set(child, instance);
                return instance;
            });
        }
        return this.wrapped;
    }

    get canChange(): boolean {
        return (
            this.host.canWrite &&
            this.item.countRef === null &&
            this.engineRepeat.nodeType === 'repeat-range:uncontrolled'
        );
    }

    get setAside(): number {
        return this.host.setAside(this.engineRepeat);
    }

    override get visible(): boolean {
        return this.relevant && (this.canChange || this.instances.length > 0);
    }

    add(after?: RepeatInstance): RepeatInstance {
        if (!this.canChange) throw new FormError('repeat_fixed', { field: this.field });
        const at = after ? after.position : this.instances.length;
        this.host.addInstance(this, at);
        return this.instances[at] as InstanceNode;
    }

    remove(instance: RepeatInstance): () => RepeatInstance {
        if (!this.canChange) throw new FormError('repeat_fixed', { field: this.field });
        return this.host.removeInstance(this, instance as InstanceNode);
    }
}

export class InstanceNode extends Base implements RepeatInstance {
    readonly kind = 'instance';
    children: readonly FormNode[] = [];

    constructor(
        host: NodeHost,
        readonly engineInstance: RepeatInstanceNode,
        item: LayoutItem,
        override readonly parent: RepeatNode,
    ) {
        super(host, engineInstance, item, parent);
    }

    get position(): number {
        return this.parent.instances.indexOf(this) + 1;
    }
}

abstract class AskedNode extends Base {
    override readonly engineNode: EngineLeaf;

    constructor(host: NodeHost, node: EngineLeaf, item: LayoutItem, parent: ParentNode | null) {
        super(host, node, item, parent);
        this.engineNode = node;
    }

    get hint(): Text | null {
        return textOf(this.engineNode.currentState.hint);
    }

    get guidance(): Text | null {
        return guidanceOf(this.engineNode.currentState.hint);
    }

    protected get written(): string {
        return this.engineNode.currentState.instanceValue;
    }
}

export class NoteNode extends AskedNode implements Note {
    readonly kind = 'note';

    get value(): string | null {
        return this.written || null;
    }
}

const choices = new WeakMap<SelectItem, Choice>();

class ListChoice implements Choice {
    constructor(private readonly item: SelectItem) {}

    get value(): string {
        return this.item.value;
    }

    get label(): Text {
        const text = textOf(this.item.label);
        return text && (text.plain !== '' || !this.gone) ? text : plainText(this.item.value);
    }

    get gone(): boolean {
        return this.item.properties.some(([name]) => name === GONE);
    }

    get media(): Media {
        return mediaOf(this.item.label);
    }

    get properties(): Readonly<Record<string, string>> {
        return Object.fromEntries(this.item.properties.filter(([name]) => name !== GONE));
    }
}

const problems = new WeakMap<AnyViolation, Problem>();

export class QuestionNode<T extends QuestionType = QuestionType> extends AskedNode implements QuestionOf<T> {
    readonly kind = 'question';
    readonly type: T;
    private readonly told = shallowRef(false);
    private read: { text: string; value: Answers[T] } | null = null;
    private listed: { from: readonly SelectItem[]; choices: readonly Choice[] } | null = null;

    constructor(
        host: NodeHost,
        node: EngineLeaf,
        item: LayoutItem,
        parent: ParentNode | null,
        private readonly facts: ControlFacts,
    ) {
        super(host, node, item, parent);
        this.type = facts.type as T;
    }

    get settings(): Settings {
        const { settings } = this.facts;
        if (!settings.range || this.engineNode.nodeType !== 'range') return settings;
        const ticks = (this.engineNode as RangeNode).currentState.tickLabels.map((t) => ({
            value: t.value,
            label: textOf(t.label) ?? plainText(String(t.value)),
        }));
        return ticks.length === 0 ? settings : { ...settings, range: { ...settings.range, ticks } };
    }

    get readonly(): boolean {
        return !this.host.canWrite || this.engineNode.currentState.readonly;
    }

    get required(): boolean {
        return this.engineNode.currentState.required;
    }

    get value(): Answers[T] {
        const text = this.written;
        if (this.read?.text !== text) {
            const value = isWritten(this.type) ? decode(this.type, text) : this.fileFor(text);
            this.read = { text, value: value as Answers[T] };
        }
        return this.read.value;
    }

    /** A file is known by its name only. A picture the form puts there itself is `jr://images/roof.png`. */
    private fileFor(name: string): SessionFile | null {
        if (name === '') return null;
        if (name.startsWith('jr://'))
            return fileElsewhere(fileName(name), () => this.host.formFile(fileName(name)));
        const missing = () => Promise.reject(new FormError('form_file_missing', { name }));
        return this.host.files.get(name) ?? fileElsewhere(name, missing);
    }

    get answered(): boolean {
        return this.written !== '';
    }

    get choices(): readonly Choice[] {
        const { nodeType } = this.engineNode;
        if (nodeType !== 'select' && nodeType !== 'rank') return [];
        const from = (this.engineNode as SelectNode | RankNode).currentState.valueOptions;
        if (this.listed?.from !== from)
            this.listed = { from, choices: from.map((item) => this.choiceOf(item)) };
        return this.listed.choices;
    }

    private choiceOf(item: SelectItem): Choice {
        const before = choices.get(item);
        if (before) return before;
        const choice = new ListChoice(item);
        choices.set(item, choice);
        return choice;
    }

    get problem(): Problem | null {
        const { violation } = this.engineNode.validationState;
        // A rule that cannot be worked out is the form's fault, not the person's; see FormSession.errors.
        if (!violation || violation.condition === 'error' || !this.relevant) return null;
        const before = problems.get(violation);
        if (before) return before;
        const problem: Problem = { kind: violation.condition, message: textOf(violation.message) };
        problems.set(violation, problem);
        return problem;
    }

    get error(): Problem | null {
        return this.told.value ? this.problem : null;
    }

    get status(): QuestionStatus {
        const kind = this.problem?.kind;
        if (kind === 'constraint') return 'problem';
        if (this.answered) return 'answered';
        return kind === 'required' ? 'missing' : 'empty';
    }

    setValue(value: AnswerInput<T>): void {
        if (this.readonly) throw new FormError('question_readonly', { field: this.field });
        const text = this.encoded(value);
        if (text !== this.written) {
            write(this.engineNode, text);
            this.host.changed(this as unknown as Question, text);
        }
        if (!this.problem) this.told.value = false;
    }

    private encoded(value: AnswerInput<T>): string {
        const { type } = this;
        if (!isWritten(type)) return value instanceof Blob ? this.host.files.add(value).name : '';
        try {
            const context = { choices: this.choices, scale: this.facts.settings.range };
            return encode(type, value as Answers[typeof type], context);
        } catch (e) {
            if (!(e instanceof Refused)) throw e;
            throw new FormError('answer_invalid', { field: this.field, reason: e.message });
        }
    }

    clear(): void {
        const empty = Array.isArray(this.value) ? [] : this.type === 'acknowledge' ? false : null;
        this.setValue(empty as AnswerInput<T>);
    }

    check(): Problem | null {
        this.told.value = this.problem !== null;
        return this.problem;
    }
}

/** Makes the nodes a person sees, in the order of the form's body. */
export function buildNodes(
    host: NodeHost,
    items: readonly LayoutItem[],
    parent: ParentNode | null,
    scope: Scope,
): FormNode[] {
    return items.flatMap((item) => buildNode(host, item, parent, scope) ?? []);
}

function buildNode(
    host: NodeHost,
    item: LayoutItem,
    parent: ParentNode | null,
    scope: Scope,
): FormNode | null {
    const node = item.ref === null ? null : scope.get(item.ref);
    if (item.kind === 'group') {
        const group = new GroupBlock(host, node, item, parent);
        group.children = buildNodes(host, item.children, group, scope);
        return group;
    }
    if (!node) return null;
    if (isRepeat(node)) {
        const countNode = item.countRef === null ? null : scope.get(item.countRef);
        return new RepeatNode(host, node as EngineRepeat, item, parent, countNode, (repeat, child) => {
            const instance = new InstanceNode(host, child, item, repeat);
            instance.children = buildNodes(host, item.children, instance, new Scope(child, scope));
            return instance;
        });
    }
    if (!item.control || !isLeaf(node)) return null;
    if (item.control.isNote) return new NoteNode(host, node, item, parent);
    return new QuestionNode(host, node, item, parent, item.control) as unknown as Question;
}
