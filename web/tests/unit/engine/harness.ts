// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Runs in the browser: carries out the steps of a conformance case against `@/engine`. */

import { createSession, FormError, loadForm } from '@/engine';
import { decode, isWritten } from '@/engine/answers';
import type {
    AnyFormNode,
    FormDefinition,
    FormSession,
    Question,
    Repeat,
    RepeatInstance,
} from '@/engine/types';
import type { Case, Expected, FieldExpectation, Start, Step } from './format';

export interface CaseInput {
    readonly xform: string;
    readonly files: Readonly<Record<string, string>>;
    readonly test: Case;
}

function fail(what: string): never {
    throw new Error(what);
}

function show(value: unknown): string {
    return JSON.stringify(value);
}

function matches(actual: string | null, expected: Expected): boolean {
    if (expected === null || typeof expected === 'string') return actual === expected;
    return actual !== null && new RegExp(`^(?:${expected.matches})$`, 'u').test(actual);
}

function mustMatch(what: string, actual: string | null, expected: Expected): void {
    if (!matches(actual, expected)) fail(`${what} is ${show(actual)}, not ${show(expected)}`);
}

/** Names and text of a record, for comparing without regard to prefixes, comments or empty lines. */
function outlineOf(element: Element): string {
    const attributes = Array.from(element.attributes)
        .filter((a) => a.name !== 'xmlns' && a.prefix !== 'xmlns')
        .map((a) => ` ${a.localName}=${show(a.value)}`)
        .sort()
        .join('');
    const children = Array.from(element.children);
    const inside = children.length > 0 ? children.map(outlineOf).join('') : (element.textContent ?? '');
    return `<${element.localName}${attributes}>${inside}</>`;
}

function parse(xml: string): Element {
    return new DOMParser().parseFromString(xml, 'application/xml').documentElement;
}

/** The text at `/data/hh[2]/name` or `/data/meta/entity/@id`; null when there is no such element. */
function valueAt(root: Element, path: string): string | null {
    const [first, ...steps] = path.split('/').slice(1);
    if (first !== root.localName) return null;
    let at: Element | undefined = root;
    for (const step of steps) {
        if (step.startsWith('@')) return at?.getAttribute(step.slice(1)) ?? null;
        const [, name, position = '1'] = /^([^[]+)(?:\[(\d+)\])?$/.exec(step) ?? [];
        at = Array.from(at?.children ?? []).filter((c) => c.localName === name)[Number(position) - 1];
        if (!at) return null;
    }
    return at.children.length > 0 ? '…' : (at.textContent ?? '');
}

class Run {
    private session!: FormSession;
    private undo: (() => RepeatInstance) | null = null;
    private xml = '';
    /** The orders in which the choices of a question were seen. */
    private readonly orders = new Map<string, string[]>();

    private constructor(
        private readonly input: CaseInput,
        private form: FormDefinition,
        private readonly start: Start,
    ) {}

    static async of(input: CaseInput): Promise<Run> {
        return new Run(input, await load(input), input.test.start ?? {});
    }

    async open(options: Partial<Parameters<typeof createSession>[1]> = {}): Promise<void> {
        const { language, user, device, prefill, location, record, mode = 'new' } = this.start;
        const [lat = 0, lon = 0, alt = null, acc = null] = location?.split(' ').map(Number) ?? [];
        this.session = await createSession(this.form, {
            mode,
            layout: 'screens',
            ...(language === undefined ? {} : { language }),
            ...(user ? { user } : {}),
            ...(device === undefined ? {} : { device }),
            ...(prefill ? { prefill } : {}),
            ...(record === undefined ? {} : { record: { xml: record } }),
            ...(location === undefined ? {} : { location: () => Promise.resolve({ lat, lon, alt, acc }) }),
            ...options,
        });
        await this.placeTaken();
    }

    /** A place taken in the background arrives a moment later. */
    private async placeTaken(): Promise<void> {
        if (this.start.location !== undefined) await new Promise((done) => setTimeout(done, 0));
    }

    close(): void {
        this.session.close();
    }

    private node(path: string): AnyFormNode {
        return this.session.find(path) ?? fail(`there is no ${path}`);
    }

    private question(path: string): Question {
        const node = this.node(path);
        return node.kind === 'question' ? node : fail(`${path} is a ${node.kind}, not a question`);
    }

    private repeat(path: string): Repeat {
        const node = this.node(path);
        return node.kind === 'repeat' ? node : fail(`${path} is a ${node.kind}, not a repeat`);
    }

    private give(path: string, text: string | null): void {
        const question = this.question(path);
        if (text === null) question.clear();
        else if (!isWritten(question.type)) fail(`${path} takes a file`);
        else question.setValue(decode(question.type, text) as never);
    }

    private valueOf(node: AnyFormNode): string | null {
        const { engineNode } = node as unknown as {
            engineNode: { currentState: { instanceValue?: string } };
        };
        return engineNode.currentState.instanceValue || null;
    }

    async step(step: Step): Promise<void> {
        if (step.now !== undefined) await globalThis.setClock(step.now);
        for (const [path, text] of Object.entries(step.set ?? {})) this.give(path, text);
        for (const [path, text] of Object.entries(step.refuse ?? {})) this.mustRefuse(path, text);
        for (const [path, type] of Object.entries(step.file ?? {})) {
            const file = type === null ? null : new Blob(['x'], { type });
            (this.question(path).setValue as (value: Blob | null) => void)(file);
        }
        await this.placeTaken();
        if (step.next) this.next(step.next, step.leave);
        if (step.back !== undefined && this.session.previous() !== step.back)
            fail(`going back was ${!step.back}`);
        if (step.go !== undefined && !this.session.goTo(step.go)) fail(`cannot go to ${step.go}`);
        if (step.add !== undefined) {
            const after = step.after === undefined ? undefined : (this.node(step.after) as RepeatInstance);
            this.repeat(step.add).add(after);
        }
        if (step.remove !== undefined) {
            const instance = this.node(step.remove) as RepeatInstance;
            this.undo = instance.parent.remove(instance);
        }
        if (step.undo) this.undo?.();
        if (step.language !== undefined) this.session.setLanguage(step.language);
        if (step.lists) this.form = await load(this.input, step.lists);
        if (step.reopen) await this.reopen();
        if (step.finalise) await this.finalise(step.finalise);
        if (step.edit) await this.edit();
        this.look(step);
    }

    private next(expected: string, leave: string | undefined): void {
        const move = this.session.next(leave === undefined ? {} : { leave: this.repeat(leave) });
        const outcome = move.moved ? 'moved' : move.reason;
        if (outcome !== expected) fail(`next gave ${outcome}, not ${expected}, at ${this.place()}`);
    }

    private mustRefuse(path: string, text: string): void {
        const before = this.valueOf(this.node(path));
        try {
            this.give(path, text);
        } catch (e) {
            if (!(e instanceof FormError)) throw e;
            if (this.valueOf(this.node(path)) !== before) fail(`${path} was refused but changed`);
            return;
        }
        fail(`${path} took ${show(text)}`);
    }

    private async reopen(): Promise<void> {
        const draft = this.session.save();
        this.session.close();
        await this.open({ draft });
    }

    private async edit(): Promise<void> {
        this.session.close();
        await this.open({ mode: 'edit', record: { xml: this.xml } });
    }

    private async finalise(expected: 'ok' | 'problems'): Promise<void> {
        const result = await this.session.finalise();
        if (result.ok !== (expected === 'ok')) {
            fail(
                result.ok
                    ? 'the record was accepted'
                    : `problems: ${result.problems.map((p) => p.question.path)}`,
            );
        }
        if (result.ok) this.xml = result.record.xml;
    }

    private place(): string {
        const { page } = this.session;
        return page === null ? 'end' : (page.node?.path ?? '');
    }

    private look(step: Step): void {
        if (step.page !== undefined && this.place() !== step.page)
            fail(`the page is ${this.place()}, not ${step.page}`);
        if (step.pages) {
            const pages = this.session.pages.map((p) => p.node?.path ?? '');
            if (show(pages) !== show(step.pages))
                fail(`the pages are ${show(pages)}, not ${show(step.pages)}`);
        }
        if (step.problems) {
            const problems = Object.fromEntries(this.session.problems.map((p) => [p.question.path, p.kind]));
            if (show(problems) !== show(step.problems)) fail(`the problems are ${show(problems)}`);
        }
        for (const [path, expected] of Object.entries(step.expect ?? {})) this.lookAt(path, expected);
        const root =
            step.record || step.xml !== undefined ? parse(this.xml || fail('nothing was finalised')) : null;
        for (const [path, expected] of Object.entries(step.record ?? {})) {
            mustMatch(`the record's ${path}`, valueAt(root as Element, path), expected);
        }
        if (step.xml !== undefined) this.compare(root as Element, parse(step.xml));
    }

    /** IDs and times are written `*` in the expected record. */
    private compare(actual: Element, expected: Element): void {
        const pattern = outlineOf(expected)
            .split('*')
            .map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
            .join('[^<>"]+');
        if (!new RegExp(`^${pattern}$`).test(outlineOf(actual))) {
            fail(`the record is ${outlineOf(actual)}\n not ${outlineOf(expected)}`);
        }
    }

    private lookAt(path: string, expected: FieldExpectation): void {
        const node = this.node(path);
        const check = (what: string, actual: unknown, wanted: unknown) => {
            if (wanted !== undefined && show(actual) !== show(wanted)) {
                fail(`${path}: ${what} is ${show(actual)}, not ${show(wanted)}`);
            }
        };
        const text = (
            what: string,
            actual: { plain: string } | null | undefined,
            wanted: Expected | undefined,
        ) => {
            if (wanted !== undefined) mustMatch(`${path}: ${what}`, actual?.plain ?? null, wanted);
        };
        check('relevant', node.relevant, expected.relevant);
        if (expected.value !== undefined) mustMatch(path, this.valueOf(node), expected.value);
        text('label', node.label, expected.label);
        if (node.kind === 'question' || node.kind === 'note') {
            text('hint', node.hint, expected.hint);
            text('guidance', node.guidance, expected.guidance);
        }
        if (node.kind !== 'instance') {
            for (const form of ['image', 'bigImage', 'audio', 'video'] as const) {
                check(form, node.media[form], expected[form]);
            }
        }
        if (node.kind === 'repeat') check('entries', node.instances.length, expected.entries);
        if (node.kind !== 'question') return;
        check('required', node.required, expected.required);
        check('readonly', node.readonly, expected.readonly);
        const choices = node.choices.map((c) => c.value);
        if (expected.mixed) this.lookAtOrder(path, choices, expected);
        else check('choices', choices, expected.choices);
        if (expected.choiceLabels)
            check(
                'choice labels',
                node.choices.map((c) => c.label.plain),
                expected.choiceLabels,
            );
        if (expected.gone)
            check(
                'choices that have gone',
                node.choices.filter((c) => c.gone).map((c) => c.value),
                expected.gone,
            );
        check('problem', node.problem?.kind ?? null, expected.problem);
        text('message', node.problem?.message, expected.message);
        if (expected.shown !== undefined) check('shown', node.error !== null, expected.shown);
    }

    private lookAtOrder(path: string, actual: string[], { choices, mixed }: FieldExpectation): void {
        const all = choices ?? fail(`${path}: "mixed" needs the choices`);
        if (show([...actual].sort()) !== show([...all].sort()))
            fail(`${path}: the choices are ${show(actual)}, not those of ${show(all)}`);
        const seen = this.orders.get(path) ?? [show(all)];
        const order = show(actual);
        if (mixed === 'anew' ? seen.includes(order) : seen.at(-1) !== order)
            fail(`${path}: the order is ${order}, not ${mixed}; seen were ${seen.join(', ')}`);
        this.orders.set(path, [...seen, order]);
    }
}

async function load(
    { xform, files, test }: CaseInput,
    newer: CaseInput['files'] = {},
): Promise<FormDefinition> {
    return loadForm({
        xform,
        attachments: (name) => Promise.resolve(newer[name] ?? files[name] ?? null),
        lastSaved: test.start?.lastSaved ?? null,
    });
}

/** Null when every step came out as written, otherwise what did not. */
export async function runCase(input: CaseInput): Promise<string | null> {
    const run = await Run.of(input);
    let at = 0;
    try {
        await run.open();
        for (const step of input.test.steps) {
            at++;
            await run.step(step);
        }
        run.close();
        return null;
    } catch (e) {
        return `step ${at}: ${e instanceof Error ? e.message : String(e)}`;
    }
}

/** Why a form is refused, or null when it is not. */
export async function refusal(input: CaseInput): Promise<{ code: string; message: string } | null> {
    try {
        await load(input);
        return null;
    } catch (e) {
        return e instanceof FormError
            ? { code: e.code, message: e.message }
            : { code: 'not a FormError', message: String(e) };
    }
}
