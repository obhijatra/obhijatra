// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, shallowRef } from 'vue';
import type {
    AnyFormNode,
    FieldProblem,
    FormNode,
    Move,
    OutlineItem,
    Page,
    ParentNode,
    Question,
    Repeat,
    Summary,
} from './types';
import type { GroupBlock, InstanceNode, NoteNode, QuestionNode, RepeatNode } from './nodes';

type BuiltNode = GroupBlock | RepeatNode | InstanceNode | NoteNode | QuestionNode;

function childrenOf(node: AnyFormNode): readonly AnyFormNode[] {
    if (node.kind === 'repeat') return node.instances;
    return node.kind === 'group' || node.kind === 'instance' ? node.children : [];
}

/** Every node from here down, in form order. */
function* everything(nodes: readonly AnyFormNode[]): Generator<AnyFormNode> {
    for (const node of nodes) {
        yield node;
        yield* everything(childrenOf(node));
    }
}

/** The row that heads a table of choices. It is written as a question, but nobody answers it. */
function isTableHead(node: AnyFormNode): boolean {
    return node.kind === 'question' && node.appearance.list === 'labels';
}

function questionsIn(nodes: readonly AnyFormNode[]): Question[] {
    const found: Question[] = [];
    for (const node of nodes) {
        if (!node.relevant || isTableHead(node)) continue;
        if (node.kind === 'question') found.push(node);
        else found.push(...questionsIn(childrenOf(node)));
    }
    return found;
}

class ScreenPage implements Page {
    readonly id: string;
    readonly number: Page['number'];

    constructor(
        readonly kind: Page['kind'],
        readonly node: AnyFormNode | null,
        readonly nodes: readonly AnyFormNode[],
        readonly trail: readonly ParentNode[],
    ) {
        this.id = node?.id ?? 'form';
        this.number = (node as BuiltNode | null)?.item.number ?? { section: null, question: null };
    }

    get questions(): readonly Question[] {
        return this.kind === 'repeat' ? [] : questionsIn(this.nodes);
    }

    get visible(): boolean {
        if (this.node?.kind === 'instance') return this.node.children.some((c) => c.visible);
        return this.node?.visible ?? true;
    }

    /** Entries of repeats this page is in, innermost first. */
    get entries(): InstanceNode[] {
        const around = this.node?.kind === 'instance' ? [...this.trail, this.node] : this.trail;
        return around.filter((n) => n.kind === 'instance').reverse() as InstanceNode[];
    }

    isWithin(node: AnyFormNode): boolean {
        return this.trail.includes(node as ParentNode);
    }
}

/** The form as a row of screens, by the rules of ODK Collect: one question at a time, field lists together. */
export class Screens {
    private readonly made = new WeakMap<AnyFormNode, ScreenPage>();
    private readonly at = shallowRef<ScreenPage | null>(null);
    private readonly whole: ScreenPage;

    /** Every page there can be with the entries there are, whether or not it applies now. */
    private readonly possible = computed(() => this.layPages());
    readonly pages = computed(() => this.possible.value.filter((p) => p.visible));
    private readonly open = computed(() => new Set<Page>(this.pages.value));
    readonly page = computed(() => {
        const at = this.at.value;
        // Whether it is still there comes first: what is in an entry that was taken out can say nothing any more.
        if (!at || (this.possible.value.includes(at) && at.visible)) return at;
        return this.closestTo(at);
    });
    readonly questions = computed(() => questionsIn(this.nodes));
    readonly outline = computed(() => this.outlineOf(this.nodes, 0));
    readonly summary = computed(() => this.count());

    constructor(
        private readonly nodes: readonly FormNode[],
        private readonly layout: 'screens' | 'single',
    ) {
        this.whole = new ScreenPage('form', null, nodes, []);
        this.at.value = this.pages.value[0] ?? null;
    }

    private layPages(): ScreenPage[] {
        if (this.layout === 'single') return [this.whole];
        const pages: ScreenPage[] = [];
        this.lay(this.nodes, [], pages);
        return pages;
    }

    private lay(nodes: readonly FormNode[], trail: readonly ParentNode[], pages: ScreenPage[]): void {
        for (const node of nodes) {
            if (node.kind === 'repeat') {
                pages.push(this.pageFor('repeat', node, trail));
                const inside = [...trail, node];
                for (const entry of node.instances) {
                    if (node.appearance.fieldList) pages.push(this.pageFor('group', entry, inside));
                    else this.lay(entry.children, [...inside, entry], pages);
                }
            } else if (node.kind === 'group') {
                if (node.appearance.fieldList) pages.push(this.pageFor('group', node, trail));
                else this.lay(node.children, [...trail, node], pages);
            } else {
                pages.push(this.pageFor('question', node, trail));
            }
        }
    }

    private pageFor(kind: Page['kind'], node: AnyFormNode, trail: readonly ParentNode[]): ScreenPage {
        const before = this.made.get(node);
        if (before) return before;
        const nodes = kind === 'group' ? childrenOf(node) : [node];
        const page = new ScreenPage(kind, node, nodes, trail);
        this.made.set(node, page);
        return page;
    }

    /** Where to stand when the page someone was on no longer applies or is gone. */
    private closestTo(gone: ScreenPage): ScreenPage | null {
        const all = this.possible.value;
        const at = all.indexOf(gone);
        if (at < 0) {
            for (const node of gone.trail.slice().reverse()) {
                const page = node.kind === 'repeat' ? this.made.get(node) : undefined;
                if (page && all.includes(page) && page.visible) return page;
            }
        }
        return (
            all.slice(at + 1).find((p) => p.visible) ??
            all.slice(0, Math.max(at, 0)).findLast((p) => p.visible) ??
            null
        );
    }

    check(questions: readonly Question[]): FieldProblem[] {
        for (const question of questions) question.check();
        return this.problemsOf(questions);
    }

    problemsOf(questions: readonly Question[]): FieldProblem[] {
        return questions.flatMap((question) => {
            const { problem } = question;
            const page = problem && this.pageOf(question);
            return page ? [{ question, page, kind: problem.kind, message: problem.message }] : [];
        });
    }

    next(leave: Repeat | undefined): Move {
        const page = this.page.value;
        if (!page) return { moved: true, page: null };
        const problems = this.check(page.questions);
        if (problems.length > 0) return { moved: false, reason: 'problems', problems };

        const pages = this.pages.value;
        const skipsEntries = page.kind === 'repeat' && page.node === leave;
        const rest = pages.slice(pages.indexOf(page) + 1);
        const target = rest.find((p) => !(skipsEntries && leave && p.isWithin(leave))) ?? null;
        const repeat = skipsEntries ? null : this.offersAnother(page, target, leave);
        if (repeat) return { moved: false, reason: 'add_another', repeat };
        this.at.value = target;
        return { moved: true, page: target };
    }

    /** The innermost repeat whose last entry ends here and that has not been answered with "no" yet. */
    private offersAnother(
        page: ScreenPage,
        target: ScreenPage | null,
        leave: Repeat | undefined,
    ): Repeat | null {
        const ended = page.entries.filter((entry) => !target?.isWithin(entry.parent));
        const from = ended.findIndex((entry) => entry.parent === leave) + 1;
        const entry = ended
            .slice(from)
            .find(({ parent, position }) => parent.canChange && position === parent.instances.length);
        return entry?.parent ?? null;
    }

    previous(): boolean {
        const pages = this.pages.value;
        const page = this.page.value;
        const before = page ? pages[pages.indexOf(page) - 1] : pages.at(-1);
        if (!before) return false;
        this.at.value = before;
        return true;
    }

    goTo(page: Page | null): boolean {
        if (page !== null && !this.open.value.has(page)) return false;
        this.at.value = page as ScreenPage | null;
        return true;
    }

    /** The page a node is on. For a group or entry that is spread over pages, the first of them. */
    pageOf(node: AnyFormNode): Page | null {
        if (this.layout === 'single') return node.relevant ? this.whole : null;
        const open = this.open.value;
        const own = this.made.get(node);
        if (own && open.has(own)) return own;
        for (let at: AnyFormNode | null = node.parent; at; at = at.parent) {
            const page = this.made.get(at);
            if (page?.kind === 'group' && open.has(page)) return page;
        }
        const inside = childrenOf(node).length > 0;
        return inside ? (this.pages.value.find((p) => p.isWithin(node)) ?? null) : null;
    }

    find(path: string): AnyFormNode | null {
        for (const node of everything(this.nodes)) {
            // A group that is only words on a screen has no path of its own but that of its first question.
            if (node.kind === 'group' && node.field === '') continue;
            if (node.path === path || node.field === path) return node;
        }
        return null;
    }

    private outlineOf(nodes: readonly AnyFormNode[], depth: number): OutlineItem[] {
        const items: OutlineItem[] = [];
        for (const node of nodes) {
            if (!node.visible || node.kind === 'note' || isTableHead(node)) continue;
            const page = this.pageOf(node);
            const isListed = page !== null && (node.kind !== 'group' || node.label !== null);
            if (isListed) items.push({ node, page, depth });
            items.push(...this.outlineOf(childrenOf(node), isListed ? depth + 1 : depth));
        }
        return items;
    }

    private count(): Summary {
        const counts = { answered: 0, notRelevant: 0, leftBlank: 0, problems: 0 };
        for (const node of everything(this.nodes)) {
            if (node.kind !== 'question' || isTableHead(node)) continue;
            if (!node.relevant) counts.notRelevant++;
            else if (node.status === 'answered') counts.answered++;
            else if (node.status === 'empty') counts.leftBlank++;
            else counts.problems++;
        }
        return counts;
    }
}
