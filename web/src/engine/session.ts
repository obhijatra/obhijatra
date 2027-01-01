// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyNode, FormLanguage, RootNode } from '@getodk/xforms-engine';
import { computed, markRaw } from 'vue';
import { randomId } from '@/lib/uuid';
import type { Batch } from './batch';
import {
    draftXml,
    EntryCopies,
    HiddenAnswers,
    openingTagOf,
    recordXml,
    valuesIn,
    withDeprecatedId,
    withOwnId,
    type EntriesAside,
} from './draft';
import { FormError } from './errors';
import { FileStore } from './files';
import type { LayoutItem } from './layout';
import {
    buildNodes,
    copyEntries,
    copyFields,
    isAttribute,
    isLeaf,
    isLeftOut,
    leavesOf,
    Scope,
    write,
    type EngineRepeat,
    type GroupBlock,
    type InstanceNode,
    type NodeHost,
    type RepeatNode,
} from './nodes';
import type { Offers } from './offers';
import type { PreparedForm } from './prepare';
import { Screens } from './screens';
import { TriggerRunner, type TriggerHost } from './triggers';
import { metaIn } from './xml';
import type {
    AnyFormNode,
    CalculationError,
    Draft,
    FinaliseResult,
    FormNode,
    FormSession,
    Move,
    Page,
    Question,
    Repeat,
    RepeatInstance,
    SessionEvent,
    SessionFile,
    SessionMode,
    SessionOptions,
} from './types';

/** More entries than any real household or class; a slip of the finger must not freeze a phone. */
const MOST_ENTRIES = 1000;
/** Up to this many entries are made at once even while the answer they come from breaks a rule. */
const FEW_ENTRIES = 20;

export interface SessionParts {
    readonly form: PreparedForm;
    readonly root: RootNode;
    readonly offers: Offers;
    readonly batch: Batch;
    /** What the draft had set aside. */
    readonly aside: EntriesAside;
    readonly options: SessionOptions;
    readonly formFile: (name: string) => Promise<Blob>;
    readonly place: () => Promise<string>;
    readonly onClose: () => void;
}

/** Counted repeats, and what contains them, so that a form without any costs nothing. */
function countedItems(items: readonly LayoutItem[], found = new Set<LayoutItem>()): Set<LayoutItem> {
    for (const item of items) {
        countedItems(item.children, found);
        if (item.countRef !== null || item.children.some((c) => found.has(c))) found.add(item);
    }
    return found;
}

/** Also fields no question asks for, such as `meta/audit`. */
function holdsFile(node: AnyNode): boolean {
    const { bind } = node.definition as unknown as { bind: { type: { resolved: string } } };
    return bind.type.resolved === 'binary';
}

function replacedBy({ mode, draft, record }: SessionOptions): string | null {
    if (draft) return metaIn(draft.xml, 'deprecatedID');
    return mode === 'edit' && record ? metaIn(record.xml, 'instanceID') : null;
}

export class Session implements FormSession, NodeHost, TriggerHost {
    readonly mode: SessionMode;
    readonly nodes: readonly FormNode[];
    readonly files: FileStore;

    private readonly root: RootNode;
    private readonly screens: Screens;
    private readonly openingTag: string;
    private readonly now: () => number;
    private readonly counted: ReadonlySet<LayoutItem>;
    readonly hidden = new HiddenAnswers();
    private readonly entries: EntryCopies;
    private readonly triggers: TriggerRunner;
    /** The record that this one takes the place of. The engine does not always know it. */
    private readonly replaced: string | null;
    private readonly spareId = `uuid:${randomId()}`;
    private doubtful: Question | null = null;
    private closed = false;
    private readonly allProblems = computed(() => this.screens.problemsOf(this.screens.questions.value));

    constructor(private readonly parts: SessionParts) {
        const { form, root, offers, options } = parts;
        this.mode = options.mode;
        this.root = root;
        this.now = options.now ?? Date.now;
        this.files = new FileStore((options.draft ?? options.record)?.files ?? [], this.now);
        this.openingTag = openingTagOf(root);
        this.counted = countedItems(form.layout);
        this.replaced = replacedBy(options);
        const language = options.language ?? options.draft?.language;
        if (language !== undefined) this.useLanguage(language);
        this.nodes = buildNodes(this, form.layout, null, new Scope(root, null));
        this.entries = new EntryCopies(this.hidden, offers);
        this.entries.bringBack(root, parts.aside);
        this.triggers = new TriggerRunner(form.triggers, this);
        if (this.canWrite) {
            const isOld = options.draft !== undefined || options.record !== undefined;
            if (isOld && !options.draft) this.addLeftOut(this.nodes, false);
            if (isOld) this.triggers.begin([root], ['opened']);
            else this.beginRecord();
            this.settle();
        }
        this.screens = new Screens(this.nodes, options.layout ?? 'screens');
        if (options.draft) this.returnTo(options.draft.at);
        markRaw(this);
        this.tell({ type: 'open', at: this.now(), mode: this.mode });
        this.tellPage();
    }

    private beginRecord(): void {
        this.hidden.keepPreloads(this.root);
        this.triggers.begin([this.root], ['record', 'opened']);
        this.hidden.keepFirst(this.root);
    }

    /**
     * A finished record leaves out what does not apply. When a correction makes a group apply after all, each of
     * its repeats has a first entry, as in a new record: without one, nobody would be asked for it.
     */
    private addLeftOut(nodes: readonly FormNode[], isWithin: boolean): void {
        for (const node of nodes) {
            if (node.kind === 'group') {
                const { engineNode } = node as GroupBlock;
                const isNew = !isWithin && engineNode !== null && isLeftOut(engineNode);
                if (isNew) copyFields(engineNode, this.writeForm);
                this.addLeftOut(node.children, isWithin || isNew);
            }
            if (node.kind !== 'repeat') continue;
            for (const entry of node.instances) this.addLeftOut(entry.children, false);
            const { countNode, engineRepeat } = node as RepeatNode;
            if (!isWithin || countNode) continue;
            copyEntries(engineRepeat, this.writeForm);
            const entries = engineRepeat.currentState.children;
            // As in JavaRosa its questions have no first answers. Without an ID the row that it makes would be lost.
            this.triggers.begin(entries, ['entry'], isAttribute);
            for (const entry of entries) this.hidden.keepFirst(entry);
        }
    }

    private readonly writeForm = (field: AnyNode, value: string): void => this.hidden.write(field, value);

    private beginEntries(entries: readonly AnyNode[]): void {
        this.atOnce(() => entries.forEach((entry) => this.hidden.keepPreloads(entry)));
        this.triggers.begin(entries, ['entry']);
        for (const entry of entries) this.hidden.keepFirst(entry);
    }

    private returnTo(place: string | null | undefined): void {
        if (place === null) this.screens.goTo(null);
        const node = place ? this.screens.find(place) : null;
        const page = node && this.screens.pageOf(node);
        if (page) this.screens.goTo(page);
    }

    // ---- For the nodes ----

    get canWrite(): boolean {
        return this.mode !== 'view' && !this.closed;
    }

    formFile(name: string): Promise<Blob> {
        return this.parts.formFile(name);
    }

    place(): Promise<string> {
        return this.parts.place();
    }

    atOnce(work: () => void): void {
        this.parts.batch.run(this.root, work);
    }

    changed(question: Question, value: string): void {
        const { engineNode } = question as unknown as { engineNode: AnyNode };
        this.hidden.keep(engineNode, value);
        this.triggers.run(engineNode);
        this.doubtful = question.problem?.kind === 'constraint' ? question : null;
        this.settle();
        this.tell({ type: 'change', at: this.now(), question });
    }

    addInstance(repeat: RepeatNode, at: number): void {
        this.mustBeOpen();
        repeat.engineRepeat.addInstances(at - 1, 1);
        this.beginEntries(repeat.engineRepeat.currentState.children.slice(at, at + 1));
        this.settle();
        this.tell({ type: 'add', at: this.now(), path: repeat.instances[at]?.path ?? repeat.path });
    }

    removeInstance(repeat: RepeatNode, instance: InstanceNode): () => RepeatInstance {
        this.mustBeOpen();
        const at = instance.position - 1;
        if (at < 0) throw new FormError('field_unknown', { field: instance.field });
        const copy = this.entries.copy(instance.engineInstance);
        const { path } = instance;
        repeat.engineRepeat.removeInstances(at, 1);
        this.settle();
        this.tell({ type: 'remove', at: this.now(), path });
        return () => {
            this.mustBeOpen();
            const place = Math.min(at, repeat.instances.length);
            this.entries.put(repeat.engineRepeat, place, copy);
            const back = repeat.instances[place] as InstanceNode;
            this.settle();
            this.tell({ type: 'add', at: this.now(), path: back.path });
            return back;
        };
    }

    setAside(repeat: EngineRepeat): number {
        return this.entries.asideFrom(repeat).filter((c) => c.answered).length;
    }

    // ---- Repeats whose number of entries follows an answer ----

    /** Entries bring questions that other counts can follow, so this goes on until nothing changes. */
    settle(): void {
        if (this.counted.size === 0) return;
        for (let round = 0; round < 10; round++) if (!this.followCounts(this.nodes)) return;
    }

    private followCounts(nodes: readonly FormNode[]): boolean {
        let changed = false;
        for (const node of nodes) {
            if (!this.counted.has((node as unknown as { item: LayoutItem }).item)) continue;
            if (node.kind === 'group') changed = this.followCounts(node.children) || changed;
            if (node.kind !== 'repeat') continue;
            changed = this.followCount(node as RepeatNode) || changed;
            for (const entry of node.instances) changed = this.followCounts(entry.children) || changed;
        }
        return changed;
    }

    private followCount(repeat: RepeatNode): boolean {
        const { countNode, engineRepeat } = repeat;
        if (!countNode || !isLeaf(countNode) || !repeat.relevant) return false;
        const asked = Math.trunc(Number(countNode.currentState.instanceValue || 0));
        if (Number.isNaN(asked)) return false;
        const wanted = Math.min(Math.max(asked, 0), MOST_ENTRIES);
        const have = engineRepeat.currentState.children.length;
        if (wanted === have) return false;
        if (wanted < have) this.shorten(engineRepeat, wanted);
        else if (wanted - have > FEW_ENTRIES && this.doubtful?.problem) return false;
        else this.lengthen(engineRepeat, wanted);
        return true;
    }

    private shorten(repeat: EngineRepeat, wanted: number): void {
        const entries = repeat.currentState.children;
        const copies = entries.slice(wanted).map((e) => this.entries.copy(e));
        this.entries.setAside(repeat, [...copies, ...this.entries.asideFrom(repeat)]);
        repeat.removeInstances(wanted, entries.length - wanted);
    }

    private lengthen(repeat: EngineRepeat, wanted: number): void {
        const have = repeat.currentState.children.length;
        const copies = this.entries.asideFrom(repeat);
        const back = copies.slice(0, wanted - have);
        back.forEach((copy, i) => this.entries.put(repeat, have + i, copy));
        this.entries.setAside(repeat, copies.slice(back.length));
        const old = have + back.length;
        if (old < wanted) repeat.addInstances(old - 1, wanted - old);
        this.beginEntries(repeat.currentState.children.slice(old));
    }

    // ---- Languages ----

    get language(): string {
        return this.root.currentState.activeLanguage.language;
    }

    private useLanguage(name: string): boolean {
        const wanted = name.trim().toLowerCase();
        const languages = this.root.languages as readonly FormLanguage[];
        const found =
            languages.find((l) => l.language.toLowerCase() === wanted) ??
            languages.find((l) => /\(([\w-]+)\)\s*$/.exec(l.language)?.[1]?.toLowerCase() === wanted);
        // A form without languages has one that is made up, which the engine does not accept back.
        if (!found || found.isSyntheticDefault) return false;
        this.root.setLanguage(found);
        return true;
    }

    setLanguage(name: string): void {
        this.mustBeOpen();
        if (this.useLanguage(name)) this.tell({ type: 'language', at: this.now(), language: this.language });
    }

    // ---- Screens ----

    get pages(): readonly Page[] {
        return this.screens.pages.value;
    }

    get page(): Page | null {
        return this.screens.page.value;
    }

    get isFirst(): boolean {
        return this.page === null ? this.pages.length === 0 : this.page === this.pages[0];
    }

    next(options: { leave?: Repeat } = {}): Move {
        const move = this.screens.next(options.leave);
        if (move.moved) this.tellPage();
        else if (move.reason === 'problems') {
            this.tell({ type: 'problems', at: this.now(), count: move.problems.length });
        }
        return move;
    }

    previous(): boolean {
        const moved = this.screens.previous();
        if (moved) this.tellPage();
        return moved;
    }

    goTo(target: AnyFormNode | Page | string | 'end'): boolean {
        const page = this.pageFor(target);
        if (page === undefined || !this.screens.goTo(page)) return false;
        this.tellPage();
        return true;
    }

    private pageFor(target: AnyFormNode | Page | string): Page | null | undefined {
        if (target === 'end') return null;
        const wanted = typeof target === 'string' ? this.find(target) : target;
        if (!wanted) return undefined;
        return 'trail' in wanted ? wanted : (this.screens.pageOf(wanted) ?? undefined);
    }

    find(path: string): AnyFormNode | null {
        return this.screens.find(path);
    }

    get outline() {
        return this.screens.outline.value;
    }

    get summary() {
        return this.screens.summary.value;
    }

    get progress(): number {
        const { page, pages } = this;
        return page === null || pages.length === 0 ? 1 : pages.indexOf(page) / pages.length;
    }

    get problems() {
        return this.allProblems.value;
    }

    // ---- The record ----

    save(): Draft {
        this.mustBeOpen();
        const aside = this.entries.allAside(this.root);
        const filesAside = Array.from(valuesIn(Object.values(aside).flat())).flatMap(
            (name) => this.files.get(name) ?? [],
        );
        return {
            xml: this.complete(draftXml(this.root, this.openingTag, this.hidden, aside)),
            at: this.page === null ? null : (this.page.node?.path ?? ''),
            language: this.language,
            files: [...this.filesIn(true).found, ...filesAside],
        };
    }

    private complete(xml: string): string {
        const whole = this.replaced === null ? xml : withDeprecatedId(xml, this.replaced);
        // A form that makes the ID from an answer can leave it empty, and the server takes no record without one.
        return this.canWrite && this.metaValue('instanceID') === null
            ? withOwnId(whole, this.spareId)
            : whole;
    }

    async finalise(): Promise<FinaliseResult> {
        this.mustBeOpen();
        this.settle();
        const problems = this.screens.check(this.screens.questions.value);
        if (problems.length > 0) {
            this.tell({ type: 'problems', at: this.now(), count: problems.length });
            return { ok: false, problems };
        }
        // Making the engine's own package is what writes the end time into the record.
        await this.root.prepareInstancePayload({ payloadType: 'monolithic' });
        const { found, missing } = this.filesIn(false);
        const record = {
            xml: this.complete(recordXml(this.root)),
            instanceId: this.metaValue('instanceID') ?? (this.canWrite ? this.spareId : ''),
            instanceName: this.metaValue('instanceName'),
            files: found,
            missingFiles: missing,
            errors: this.errors,
        };
        this.tell({ type: 'finalise', at: this.now() });
        return { ok: true, record };
    }

    private filesIn(alsoHidden: boolean): { found: SessionFile[]; missing: string[] } {
        const found: SessionFile[] = [];
        const missing: string[] = [];
        for (const node of leavesOf(this.root)) {
            if (!holdsFile(node)) continue;
            const name = alsoHidden ? this.hidden.valueOf(node) : node.currentState.instanceValue;
            if (name === '' || name.startsWith('jr://')) continue;
            const file = this.files.get(name);
            if (file) found.push(file);
            else missing.push(name);
        }
        return { found, missing };
    }

    private metaValue(name: string): string | null {
        for (const node of leavesOf(this.root)) {
            const { localName } = (node.definition as unknown as { qualifiedName: { localName: string } })
                .qualifiedName;
            if (localName !== name) continue;
            const isMeta = /\/(?:\w+:)?meta\/[^/]+$/.test(node.definition.nodeset);
            if (isMeta) return node.currentState.instanceValue.trim() || null;
        }
        return null;
    }

    get errors(): readonly CalculationError[] {
        return this.root.validationState.violations.flatMap(({ reference, violation }) =>
            violation.condition === 'error' ? [{ path: reference, reason: violation.message ?? '' }] : [],
        );
    }

    attach(field: string, file: Blob | null, name?: string): void {
        this.mustBeOpen();
        const ref = `/${this.parts.form.rootName}/${field}`;
        const node = new Scope(this.root, null).get(ref);
        if (!node || !isLeaf(node) || !holdsFile(node)) throw new FormError('field_unknown', { field });
        write(node, file ? this.files.add(file, name).name : '');
    }

    close(): void {
        if (this.closed) return;
        this.closed = true;
        this.parts.onClose();
    }

    private mustBeOpen(): void {
        if (this.closed) throw new FormError('session_closed');
    }

    private tell(event: SessionEvent): void {
        this.parts.options.onEvent?.(event);
    }

    private tellPage(): void {
        this.tell({ type: 'page', at: this.now(), page: this.page });
    }
}
