// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, inject, type InjectionKey, type Ref, shallowReactive, shallowRef } from 'vue';
import { FormError } from '@/engine/errors';
import type {
    AnswerInput,
    FormDefinition,
    FormSession,
    Problem,
    Question,
    QuestionOf,
    QuestionType,
    Text,
} from '@/engine/types';
import { formatNumber } from '@/lib/i18n/format';
import { type Speech, turns, turnsIn } from './language';
import type { TileSource } from './map/project';
import { type FillKey, t } from './wording';

/** Text in a field that cannot be read as an answer. It stays as typed until it is put right. */
export interface Unread {
    readonly question: Question;
    readonly text: string;
    readonly wrong: FillKey;
    /** Whether the person has been told yet. */
    readonly told: boolean;
}

/** What is wrong with an answer, in the form's own words or in ours. */
export interface Fault {
    readonly text: Text | string;
    /** A second sentence, such as the number that was entered. */
    readonly more: string | null;
}

export interface FillProblem {
    readonly question: Question;
    readonly fault: Fault;
}

export interface FillParts {
    readonly form: FormDefinition;
    readonly session: FormSession;
    /** The language of the form's own words. */
    readonly speech: Readonly<Ref<Speech>>;
    /** Gives a file that came with the form. */
    readonly files: (name: string) => Promise<Blob | string | null>;
    readonly maxFileBytes: number;
    readonly tiles: TileSource | null;
    /** Goes to the next page, as the Next button does. */
    readonly goOn: () => void;
    /** An answer or the number of entries has changed: time to save. */
    readonly changed: () => void;
}

type Flush = () => void | Promise<void>;

/** The record being filled in, as the controls see it. */
export class Fill implements FillParts {
    readonly form: FormDefinition;
    readonly session: FormSession;
    readonly speech: Readonly<Ref<Speech>>;
    /** Whether the page runs from right to left. */
    readonly turned: Readonly<Ref<boolean>>;
    readonly maxFileBytes: number;
    readonly tiles: TileSource | null;
    readonly files: FillParts['files'];
    readonly goOn: () => void;
    readonly changed: () => void;

    /** The question last touched, for "Clear answer". */
    readonly current = shallowRef<Question | null>(null);
    readonly unread = shallowReactive(new Map<string, Unread>());
    /** Whose answer was taken away last: its field is emptied, also of text that was no answer. */
    readonly cleared = shallowRef<{ readonly question: Question } | null>(null);

    private readonly flushes = new Set<Flush>();
    private readonly urls = new Map<string, Promise<string>>();
    private waiting: (() => void)[] = [];
    private pressing = false;

    constructor(parts: FillParts) {
        this.form = parts.form;
        this.session = parts.session;
        this.speech = parts.speech;
        this.turned = computed(() => turns(parts.speech.value, parts.session));
        this.files = parts.files;
        this.maxFileBytes = parts.maxFileBytes;
        this.tiles = parts.tiles;
        this.goOn = parts.goOn;
        this.changed = parts.changed;
        addEventListener('pointerdown', this.pressed, true);
        addEventListener('pointerup', this.released, true);
        addEventListener('pointercancel', this.released, true);
    }

    /**
     * The direction of a box that holds words of the form and ours. "auto" would not do: it passes over words that
     * name their own direction, as those of the form do.
     */
    get dir(): 'ltr' | 'rtl' {
        return this.turned.value ? 'rtl' : 'ltr';
    }

    /**
     * The direction of a question, a note or a title: its own where the form names no language, such as Urdu after an
     * English first page.
     */
    dirOf(node: { readonly label: Text | null; readonly hint?: Text | null }): 'ltr' | 'rtl' {
        const words = node.label?.plain || node.hint?.plain || '';
        const turned = turnsIn(this.speech.value, words) ?? this.turned.value;
        return turned ? 'rtl' : 'ltr';
    }

    close(): void {
        removeEventListener('pointerdown', this.pressed, true);
        removeEventListener('pointerup', this.released, true);
        removeEventListener('pointercancel', this.released, true);
        for (const url of this.urls.values()) void url.then(URL.revokeObjectURL, () => {});
        this.urls.clear();
    }

    // ---- Answers ----

    give<T extends QuestionType>(question: QuestionOf<T>, value: AnswerInput<T>): void {
        this.unread.delete(question.id);
        try {
            question.setValue(value);
        } catch (e) {
            if (!(e instanceof FormError) || e.code !== 'answer_invalid') throw e;
            this.misread(question as unknown as Question, String(value), 'answer_refused');
        }
        this.changed();
    }

    clear(question: Question): void {
        this.unread.delete(question.id);
        question.clear();
        this.cleared.value = { question };
        this.changed();
    }

    /** Keeps text that is no answer. The record then holds nothing for the question, not an older answer. */
    misread(question: Question, text: string, wrong: FillKey): void {
        this.unread.set(question.id, { question, text, wrong, told: false });
        if (question.answered) question.clear();
        this.changed();
    }

    /** Shows what is wrong with a question, if anything is. */
    check(question: Question): void {
        const unread = this.unread.get(question.id);
        if (unread) this.unread.set(question.id, { ...unread, told: true });
        else question.check();
    }

    /** What to show beside a question now. */
    faultOf(question: Question): Fault | null {
        const unread = this.unread.get(question.id);
        if (unread) return unread.told ? { text: t(unread.wrong), more: null } : null;
        return question.error && faultText(question, question.error);
    }

    /** Everything that stands in the way of finalising, in the form's order. */
    problems(): FillProblem[] {
        const found: FillProblem[] = [];
        const seen = new Set<Question>();
        for (const { question, kind, message } of this.session.problems) {
            const unread = this.unread.get(question.id);
            seen.add(question);
            found.push({
                question,
                fault: unread
                    ? { text: t(unread.wrong), more: null }
                    : faultText(question, { kind, message }),
            });
        }
        const more = [...this.unread.values()].filter(
            ({ question }) => question.relevant && !seen.has(question),
        );
        if (more.length === 0) return found;
        found.push(
            ...more.map(({ question, wrong }) => ({ question, fault: { text: t(wrong), more: null } })),
        );
        const place = new Map(this.session.outline.map((item, i) => [item.node, i]));
        const at = (p: FillProblem) => place.get(p.question) ?? Infinity;
        return found.sort((a, b) => at(a) - at(b));
    }

    // ---- Text that is still in a field ----

    /** Registers what must happen before the page is left: reading a field, ending a recording. */
    beforeLeaving(flush: Flush): () => void {
        this.flushes.add(flush);
        return () => this.flushes.delete(flush);
    }

    async flush(): Promise<void> {
        this.settle();
        for (const flush of this.flushes) await flush();
    }

    /**
     * Runs work once the finger is up. Leaving a field can make the page longer or shorter, and a button
     * that moves away under the finger does not get its press.
     */
    afterPress(work: () => void): void {
        if (this.pressing) this.waiting.push(work);
        else work();
    }

    private readonly pressed = () => {
        this.pressing = true;
    };

    private readonly released = () => {
        this.pressing = false;
        // The click comes after this event.
        if (this.waiting.length > 0) setTimeout(() => this.settle(), 0);
    };

    private settle(): void {
        const waiting = this.waiting;
        this.waiting = [];
        for (const work of waiting) work();
    }

    // ---- Files of the form ----

    /** The address of a file that came with the form. Rejects when it is missing. */
    urlOf(name: string): Promise<string> {
        let url = this.urls.get(name);
        if (!url) {
            url = this.blobOf(name).then((blob) => URL.createObjectURL(blob));
            this.urls.set(name, url);
        }
        return url;
    }

    async blobOf(name: string): Promise<Blob> {
        const file = await this.files(name);
        if (file === null) throw new FormError('form_file_missing', { name });
        return typeof file === 'string' ? new Blob([file], { type: typeOfName(name) }) : typed(file, name);
    }
}

/** A drawing is only drawn when the browser is told that it is one. */
const typeOfName = (name: string) => (/\.svg$/i.test(name) ? 'image/svg+xml' : 'text/plain');
const typed = (blob: Blob, name: string) =>
    blob.type === '' && /\.svg$/i.test(name) ? new Blob([blob], { type: 'image/svg+xml' }) : blob;

export function faultText(question: Question, problem: Problem): Fault {
    const text = problem.message ?? t(problem.kind === 'required' ? 'answer_missing' : 'answer_not_accepted');
    const isNumber = question.type === 'integer' || question.type === 'decimal' || question.type === 'range';
    const entered = isNumber && problem.kind === 'constraint' && question.value !== null;
    return {
        text,
        more: entered
            ? t('you_entered', { value: formatNumber(question.value, { maximumFractionDigits: 15 }) })
            : null,
    };
}

/** The question before what is wrong with it: "House number: Answer this." and "How old are you? Answer this." */
export const beforeFault = (name: string) => (/[?!।:.؟۔]$/.test(name) ? name : `${name}:`);

export const FILL: InjectionKey<Fill> = Symbol('fill');

export function useFill(): Fill {
    const fill = inject(FILL);
    if (!fill) throw new Error('This belongs inside <FormFiller> or <RecordView>.');
    return fill;
}
