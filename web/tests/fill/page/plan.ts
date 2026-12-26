// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * What to answer. A second session of the same form, without any screens, takes every answer first and says
 * whether it is a good one; the test then gives the same answer through the screens. In the end both records
 * must be the same.
 */

import { type FormSession, type Question, type SessionOptions, createSession, loadForm } from '@/engine';
import type { FormSource } from '@/fill';
import { elementOf } from '@/fill/tree';

/** One question for the test to answer. */
export interface Task {
    readonly element: string;
    readonly path: string;
    readonly type: Question['type'];
    readonly appearance: Question['appearance'];
    readonly value: unknown;
    readonly choices: readonly { readonly value: string; readonly label: string }[];
    readonly range: { readonly start: number; readonly end: number; readonly step: number } | null;
    /** There is nothing to choose from. */
    readonly empty: boolean;
    /** No answer of ours satisfies the form. */
    readonly stuck: boolean;
}

const point = (lat: number, lon: number) => ({ lat, lon, alt: null, acc: null });
const WALK = [point(23.7806, 90.4074), point(23.781, 90.408), point(23.7802, 90.4085)];
const DAYS = ['2024-02-29', '2026-12-25', '1990-05-17', '2027-03-01', '2026-12-26'];

function answersFor(q: Question): readonly unknown[] {
    const names = q.choices.map((c) => c.value);
    switch (q.type) {
        case 'text':
        case 'barcode':
            return q.appearance.numbers
                ? ['01712345678', '12', '5', '1234']
                : [
                      'রহিমা খাতুন',
                      'Rahima',
                      'A-12',
                      'AB123',
                      'AB1234',
                      '12',
                      'a@example.org',
                      'abcdefghij',
                      'ab',
                      '01712345678',
                      'র',
                  ];
        case 'integer':
            return [12, 3, 1, 30, 100, 0, 2, 5, 7, 45, 1000, -4];
        case 'decimal':
            return [12.5, 3.25, 1.5, 0.5, 30.5, 101.25];
        case 'range': {
            const { start, end, step } = q.settings.range!;
            const down = end < start ? -1 : 1;
            const fine = (n: number) => Number(n.toFixed(6));
            return [fine(start + down * step), fine(start + down * step * 2), end, start];
        }
        case 'date':
            return DAYS.map((d) => {
                if (q.appearance.date === 'year') return `${d.slice(0, 4)}-01-01`;
                return q.appearance.date === 'month-year' ? `${d.slice(0, 7)}-01` : d;
            });
        case 'time':
            return ['14:05:00', '08:30:00', '16:45:00'];
        case 'datetime':
            return DAYS.map((d) => `${d}T14:05`);
        case 'select_one':
            return names;
        case 'select_multiple':
            return [names.slice(0, 2), ...names.map((n) => [n]), names];
        case 'rank':
            return [[...names.slice(1), ...names.slice(0, 1)], names];
        case 'geopoint':
            return [WALK[0]];
        case 'geotrace':
        case 'geoshape':
            return [WALK];
        case 'acknowledge':
            return [true];
        default:
            return [new Blob(['x'], { type: q.type === 'file' ? 'application/pdf' : `${q.type}/x` })];
    }
}

export class Plan {
    private constructor(private readonly own: FormSession) {}

    static async make(source: FormSource, options: SessionOptions): Promise<Plan> {
        const { xform, files, lastSaved = null } = source;
        const form = await loadForm({ xform, attachments: files, lastSaved });
        return new Plan(await createSession(form, options));
    }

    /** An entry was added on the screen. */
    added(path: string): void {
        const node = this.own.find(path.replace(/\[\d+\]$/, ''));
        const repeat = node?.kind === 'instance' ? node.parent : node;
        if (repeat?.kind === 'repeat') repeat.add();
    }

    /** Answers a question here and says what was answered. */
    task(asked: Question): Task {
        const q = this.own.find(asked.path);
        if (q?.kind !== 'question') throw new Error(`the plan has no ${asked.path}`);
        const give = (value: unknown) => (q as { setValue(v: unknown): void }).setValue(value);
        const possible = answersFor(q);
        const good = possible.find((value) => {
            give(value);
            return q.problem === null;
        });
        const value = good ?? possible[0];
        if (good === undefined && possible.length > 0) give(value);
        return {
            element: elementOf(asked),
            path: asked.path,
            type: asked.type,
            appearance: { ...asked.appearance },
            value: value instanceof Blob ? null : (q.value ?? value),
            choices: asked.choices.map((c) => ({ value: c.value, label: c.label.plain })),
            range: asked.settings.range && {
                start: asked.settings.range.start,
                end: asked.settings.range.end,
                step: asked.settings.range.step,
            },
            empty: possible.length === 0,
            stuck: good === undefined && possible.length > 0,
        };
    }

    async finish(): Promise<string> {
        const result = await this.own.finalise();
        if (!result.ok) {
            const wrong = result.problems.map((p) => `${p.question.path}: ${p.kind}`);
            throw new Error(`the plan has problems: ${wrong.join(', ')}`);
        }
        return result.record.xml;
    }
}
