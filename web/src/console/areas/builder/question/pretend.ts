// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { parseAppearance } from '@/engine/appearance';
import { NO_MEDIA, plainText } from '@/engine/text';
import type { FormDefinition, FormSession, Question, QuestionType, RangeSettings } from '@/engine/types';
import { Fill } from '@/fill/context';
import { shallowRef } from 'vue';
import { parameterOf } from './parameters';

// A question that looks as in the form but takes no answer: what the screens for filling in a form need to draw its
// field. No form is opened for it, so it is there at once and also while the form has mistakes.

const SHOWN: Record<string, QuestionType> = {
    text: 'text',
    integer: 'integer',
    decimal: 'decimal',
    range: 'range',
    acknowledge: 'acknowledge',
    date: 'date',
    time: 'time',
    dateTime: 'datetime',
    geopoint: 'geopoint',
    geotrace: 'geotrace',
    geoshape: 'geoshape',
    barcode: 'barcode',
    image: 'image',
    audio: 'audio',
    video: 'video',
    file: 'file',
};
const EMPTY = new Set<QuestionType>(['geotrace', 'geoshape', 'select_multiple', 'rank']);

export const canShow = (type: string): boolean => type in SHOWN;

export interface Drawn {
    type: string;
    appearance: string;
    parameters: string;
    /** The words beside the marks of a scale, by their number. */
    marks: readonly { value: number; label: string }[];
}

/** More steps than this are not drawn one by one: somebody may still be typing the end of the scale. */
const MOST = 100;

/** The scale, with the converter's own values for what is not written; null when it makes no sense yet. */
export function scaleOf(parameters: string, marks: Drawn['marks'] = []): RangeSettings | null {
    const read = (name: string, fallback: number | null) => {
        const text = parameterOf(parameters, name);
        return text ? Number(text) : fallback;
    };
    const [start, end, step] = [read('start', 1)!, read('end', 10)!, read('step', 1)!];
    if (![start, end, step].every(Number.isFinite) || step === 0 || start === end) return null;
    if (Math.abs(step) > Math.abs(end - start)) return null;
    const some = (n: number | null) => (n !== null && Number.isFinite(n) ? n : null);
    return {
        start,
        end,
        step,
        tickInterval: some(read('tick_interval', null)) || null,
        placeholder: some(read('placeholder', null)),
        ticks: marks.map(({ value, label }) => ({ value, label: plainText(label) })),
    };
}

/** The question to draw, or null when there is nothing that could be drawn. */
export function pretend({ type, appearance, parameters, marks }: Drawn): Question | null {
    const kind = SHOWN[type];
    if (!kind) return null;
    const range = kind === 'range' ? scaleOf(parameters, marks) : null;
    if (kind === 'range' && !range) return null;
    let looks = parseAppearance(appearance);
    if (range && Math.abs((range.end - range.start) / range.step) > MOST) looks = { ...looks, range: null };
    const nothing = () => null;
    return {
        kind: 'question',
        id: 'pretended',
        path: '',
        field: '',
        parent: null,
        label: null,
        appearance: looks,
        relevant: true,
        visible: true,
        hint: null,
        guidance: null,
        media: NO_MEDIA,
        type: kind,
        settings: {
            rows: Number(parameterOf(parameters, 'rows')) || null,
            accuracyThreshold: null,
            unacceptableAccuracyThreshold: null,
            allowMockAccuracy: false,
            maxPixels: null,
            quality: parameterOf(parameters, 'quality') || null,
            incremental: false,
            autoplay: null,
            accept: null,
            range,
        },
        readonly: false,
        required: false,
        value: kind === 'acknowledge' ? false : EMPTY.has(kind) ? [] : null,
        answered: false,
        choices: [],
        problem: null,
        error: null,
        status: 'empty',
        setValue: nothing,
        clear: nothing,
        check: nothing,
    } as unknown as Question;
}

/** What the fields ask for around them: a form without anything in it. Close it when it is no longer shown. */
export const pretendedFill = (): Fill =>
    new Fill({
        form: { languages: [] } as unknown as FormDefinition,
        session: { outline: [], nodes: [], problems: [] } as unknown as FormSession,
        speech: shallowRef({ lang: undefined, dir: 'auto' }),
        files: async () => null,
        maxFileBytes: 100_000_000,
        tiles: null,
        goOn: () => {},
        changed: () => {},
    });
