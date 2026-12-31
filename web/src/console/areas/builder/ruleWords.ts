// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, Workbook } from '@/converter/types';
import { formatDate, formatList, toLocalDigits } from '@/lib/i18n/format';
import type { Option } from '@/ui/options';
import { fromIso, toDate } from '@/ui/use/dates';
import { converted } from '../forms/words';
import { wordingOf as choiceWording } from './model/choices';
import {
    answerKind,
    type AnswerKind,
    type Choosable,
    choicesOf,
    type Asking,
    wordFor,
} from './model/comparisons';
import { checkFormula, type FormulaProblem } from './model/formulas';
import { type Item, outlineOf } from './model/outline';
import { readRule, type Subject, type Test, type Value } from './model/rules';
import { sheetOf } from './model/sheets';
import { oneLine, wordingOf } from './titles';
import { typeName } from './typeWords';
import { r } from './words';

// Conditions in everyday words.

/** Whom a condition in this column is about besides other questions. */
export const subjectOf = (column: string): Subject =>
    column === 'constraint' ? '.' : column === 'choice_filter' ? 'column' : null;

/**
 * The end of the names of the texts for a comparison: "ge" is "at least" for a number and "on or after" for a day.
 */
export function comparisonWord(kind: AnswerKind | 'column', asked: Asking): string {
    const word = wordFor(asked);
    if (/^(lt|le|gt|ge)$/.test(word) && (kind === 'date' || kind === 'moment')) return `date_${word}`;
    // To the one answer of a single choice both ways of writing it say the same.
    if (kind === 'one' && word === 'has') return 'eq';
    if (kind === 'one' && word === 'has_not') return 'ne';
    if (kind === 'many' && word === 'eq') return 'only';
    if (kind === 'many' && word === 'ne') return 'not_only';
    return word;
}

/** The wording of a choice, or else its code. */
function choiceTitle(book: Workbook, choice: Choosable, language: string | null): string {
    if (choice.row === undefined) return r('other');
    const wording =
        choiceWording(book, choice.row, 'label', language) || choiceWording(book, choice.row, 'label');
    return oneLine(wording) || choice.name;
}

const options = new WeakMap<Sheet, Map<string, readonly Option[] | null>>();

/**
 * The choices of a question to choose from; null when they are not in the workbook. The same list again as long as
 * nobody changes a choice, because some have thousands.
 */
export function choiceOptions(
    book: Workbook,
    item: Item | undefined,
    language: string | null,
): readonly Option[] | null {
    const sheet = sheetOf(book, 'choices');
    if (!sheet || !item?.list) return null;
    const key = JSON.stringify([item.type, item.list, item.other && r('other'), language]);
    let known = options.get(sheet);
    if (!known) options.set(sheet, (known = new Map()));
    let all = known.get(key);
    if (all === undefined) {
        const choices = choicesOf(book, item)?.map((choice) => ({
            value: choice.name,
            label: choiceTitle(book, choice, language),
        }));
        const times = new Map<string, number>();
        for (const { label } of choices ?? []) times.set(label, (times.get(label) ?? 0) + 1);
        // Villages of the same name are told apart by their codes.
        const isAlone = (label: string, value: string) => times.get(label) === 1 || label === value;
        all =
            choices?.map(({ value, label }) => ({
                value,
                label: isAlone(label, value) ? label : `${label} (${value})`,
            })) ?? null;
        known.set(key, all);
    }
    return all;
}

/** How a question is called in a list of them: a field that the form fills in by itself has no wording. */
export function askedTitle(book: Workbook, item: Item | undefined, language: string | null): string {
    if (!item) return '';
    const isPlain = item.type === 'calculate' || item.type === 'hidden';
    return wordingOf(book, item, language) || (isPlain ? item.name : typeName(item.type));
}

const short = (text: string): string => (text.length > 60 ? `${text.slice(0, 59).trimEnd()}…` : text);

/**
 * A condition in words, for a setting that is closed: “Has children?” is “Yes” and “Age” is at least 18. A formula
 * of another shape is given as it is. Empty when there is none.
 */
export function ruleInWords(
    text: string,
    column: string,
    book: Workbook,
    id: number,
    language: string | null,
): string {
    const subject = subjectOf(column);
    const rule = readRule(text, subject);
    if (!rule) return text;
    const own = outlineOf(book).byId.get(id);
    const sentences = rule.tests.map((test) => sentence(test, subject, book, own, language));
    const whole = formatList(sentences, rule.join === 'and' ? 'conjunction' : 'disjunction');
    return whole.charAt(0).toLocaleUpperCase() + whole.slice(1);
}

function sentence(
    test: Test,
    subject: Subject,
    book: Workbook,
    own: Item | undefined,
    language: string | null,
): string {
    const outline = outlineOf(book);
    const titled = (name: string) => short(askedTitle(book, outline.byName.get(name)?.[0], language) || name);
    const item = test.question === '.' ? own : outline.byName.get(test.question)?.[0];
    const isColumn = subject === 'column';
    const answer = isColumn
        ? test.question === 'name'
            ? r('code_of')
            : r('column_of', { column: test.question })
        : test.question === '.'
          ? r('answer_itself')
          : r('answer_to', { question: titled(test.question) });
    const value = (v: Value): string => {
        switch (v.kind) {
            case 'none':
                return '';
            case 'today':
            case 'now':
                return r(v.kind);
            case 'number':
                return toLocalDigits(v.text);
            case 'date':
                return formatDate(toDate(fromIso(v.text)!));
            case 'question': {
                const name = titled(v.name);
                return test.is === 'in' || test.is === 'not_in'
                    ? r('quoted', { text: name })
                    : r('answer_of', { question: name });
            }
            case 'text': {
                if (!isColumn && answerKind(item) === 'number') return toLocalDigits(v.text);
                const all = isColumn ? null : choiceOptions(book, item, language);
                return r('quoted', { text: short(all?.find((c) => c.value === v.text)?.label ?? v.text) });
            }
        }
    };
    const word = comparisonWord(isColumn ? 'column' : answerKind(item), test);
    return r(`say_${word}` as 'say_eq', { answer, value: value(test.value) });
}

/** What is wrong with asking for this question here, for somebody who chooses it from a list. */
export function questionProblem(
    question: string,
    book: Workbook,
    id: number,
    column: string,
    language: string | null,
): { error?: string; hint?: string } | null {
    const found = question ? checkFormula(`\${${question}} != ''`, book, id, column) : null;
    if (!found) return null;
    const name = askedTitle(book, outlineOf(book).byName.get(question)?.[0], language) || question;
    switch (found.code) {
        case 'reference_ambiguous':
            return { error: r('question_ambiguous', { name: question }) };
        case 'reference_to_itself':
            return { error: r('question_itself') };
        case 'inside':
            return { error: r('question_inside', { name }) };
        case 'later':
            return { hint: r('question_later', { name }) };
        case 'other_repeat':
            return { hint: r('question_other_repeat', { name }) };
        default:
            return { error: r('question_gone', { name: question }) };
    }
}

/** What is wrong with a formula, and what to do. */
export function problemInWords(problem: FormulaProblem): string {
    const { code, name = '' } = problem;
    if (code === 'inside') return r('question_inside', { name });
    if (code === 'later') return r('question_later', { name });
    if (code === 'other_repeat') return r('question_other_repeat', { name });
    const values = { name, reference: name, function: name, found: name, column: name };
    const what = `problem_${code}` as const;
    return `${converted(what, values)} ${converted(`${what}_fix`, values)}`;
}
