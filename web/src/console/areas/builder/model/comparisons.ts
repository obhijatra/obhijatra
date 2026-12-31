// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { listsOf } from './choices';
import type { Item } from './outline';
import { type Comparison, isDay, isNumber, type Test, type Value } from './rules';
import { columnsOf, sheetOf, textOf } from './sheets';

// Which comparisons and which values make sense for an answer, by the type of its question.

/**
 * one, many: choices; moment: a day with a time; free: worked out by the form, so it can be anything; any: an answer
 * that is only there or not, such as a photo.
 */
export type AnswerKind = 'one' | 'many' | 'number' | 'date' | 'moment' | 'text' | 'free' | 'any';

const KINDS: Record<string, AnswerKind> = {
    select_one: 'one',
    select_one_from_file: 'one',
    select_one_external: 'one',
    select_multiple: 'many',
    select_multiple_from_file: 'many',
    rank: 'many',
    integer: 'number',
    decimal: 'number',
    range: 'number',
    date: 'date',
    today: 'date',
    dateTime: 'moment',
    start: 'moment',
    end: 'moment',
    calculate: 'free',
    hidden: 'free',
    // A formula would have to turn a time of day into a number first.
    time: 'any',
    acknowledge: 'any',
    image: 'any',
    audio: 'any',
    video: 'any',
    file: 'any',
    geopoint: 'any',
    geotrace: 'any',
    geoshape: 'any',
    'start-geopoint': 'any',
    'background-audio': 'any',
};

export const answerKind = (item: Item | undefined): AnswerKind => (item && KINDS[item.type]) ?? 'text';

/** What a test asks, without whom and with what: "at least", or "at least so many choices". */
export type Asking = Pick<Test, 'of' | 'is'>;

/** Known by a word: "ge", "count_ge". */
export const wordFor = ({ of, is }: Asking): string => (of ? `${of}_${is}` : is);
const asking = (words: string): readonly Asking[] =>
    words.split(' ').flatMap((word) => {
        if (!word) return [];
        const [, of, is] = /^(?:(count|length)_)?(.+)$/.exec(word)!;
        return { ...(of && { of: of as 'count' | 'length' }), is: is as Comparison };
    });

const ORDER = 'eq ne ge gt le lt';
const THERE = 'filled empty';
const ASKING: Record<AnswerKind, { answer: string; itself: string }> = {
    one: { answer: `eq ne ${THERE}`, itself: 'ne eq' },
    many: {
        answer: `has has_not count_ge count_le count_eq ${THERE}`,
        itself: 'count_le count_ge count_eq has_not has',
    },
    number: { answer: `${ORDER} ${THERE}`, itself: 'ge le gt lt ne eq' },
    date: { answer: `ge gt le lt eq ne ${THERE}`, itself: 'le lt ge gt ne eq' },
    moment: { answer: `gt lt ${THERE}`, itself: 'lt gt' },
    text: {
        answer: `eq ne length_ge length_le length_eq ${THERE}`,
        itself: 'length_ge length_le length_eq ne eq',
    },
    free: { answer: `${ORDER} ${THERE}`, itself: ORDER },
    any: { answer: THERE, itself: '' },
};

/**
 * What can be asked about an answer, or about the answer itself, the most likely first. What the form asks now is
 * always among it.
 */
export function comparisons(kind: AnswerKind, itself: boolean, now?: Asking): readonly Asking[] {
    let all = asking(ASKING[kind][itself ? 'itself' : 'answer']);
    if (!now) return all;
    // For a single choice "is" can be written in two ways that say the same. The form keeps the one it has.
    if (kind === 'one' && !now.of && (now.is === 'has' || now.is === 'has_not'))
        all = all.map((one) => ({ is: one.is === 'eq' ? 'has' : one.is === 'ne' ? 'has_not' : one.is }));
    if (all.some((one) => wordFor(one) === wordFor(now))) return all;
    return [...all, { ...(now.of && { of: now.of }), is: now.is }];
}

/** For a filter: how a column of the choices goes with an earlier answer. */
export const FILTERS: readonly Asking[] = asking('eq ne in not_in');

/** With what an answer can be compared, the most likely first. */
export function valuesFor(kind: AnswerKind | 'column', { of, is }: Asking): readonly Value['kind'][] {
    if (is === 'filled' || is === 'empty') return ['none'];
    if (is === 'in' || is === 'not_in') return ['question'];
    if (of || kind === 'number') return ['number', 'question'];
    if (kind === 'column') return ['question', 'text'];
    if (kind === 'date') return ['today', 'date', 'question'];
    if (kind === 'moment') return ['now', 'today', 'date', 'question'];
    return ['text', 'question'];
}

export const emptyValue = (kind: Value['kind']): Value =>
    kind === 'question'
        ? { kind, name: '' }
        : kind === 'none' || kind === 'today' || kind === 'now'
          ? { kind }
          : { kind, text: '' };

/** Whether somebody still has to say something. Only what is complete is written into the form. */
export function isComplete({ question, value }: Test): boolean {
    if (!question) return false;
    if (value.kind === 'question') return !!value.name;
    if (value.kind === 'number') return isNumber(value.text);
    if (value.kind === 'date') return isDay(value.text);
    return value.kind !== 'text' || value.text !== '';
}

export interface Choosable {
    /** The code of the choice. */
    name: string;
    /** Its row in the sheet; missing for "Other", which the form adds by itself. */
    row?: number;
}

/** The choices of a question; null when they are not in the workbook, or when nobody has written any. */
export function choicesOf(book: Workbook, item: Item | undefined): readonly Choosable[] | null {
    if (!item || !['select_one', 'select_multiple', 'rank'].includes(item.type)) return null;
    const list = listsOf(book)
        .get(item.list)
        ?.choices.filter((choice) => choice.name);
    if (!list?.length) return null;
    return item.other ? [...list, { name: 'other' }] : list;
}

/** The different texts in a column of the choices of a question; null when there are too many to choose from. */
export function columnValues(
    book: Workbook,
    item: Item | undefined,
    column: string,
): readonly string[] | null {
    const sheet = sheetOf(book, 'choices');
    const list = item && listsOf(book).get(item.list);
    if (!sheet || !list) return null;
    const at = columnsOf(sheet).findIndex((meaning) => meaning?.key === column);
    if (at < 0) return null;
    const all = new Set(list.choices.map((choice) => textOf(sheet.rows[choice.row]?.cells[at])));
    all.delete('');
    return all.size && all.size <= 50 ? [...all] : null;
}
