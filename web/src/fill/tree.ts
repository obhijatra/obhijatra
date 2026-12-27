// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AnyFormNode, FormSession, Note, Question, Repeat, RepeatInstance } from '@/engine/types';
import {
    formatBytes,
    formatDate,
    formatList,
    formatNumber,
    formatTime,
    toLocalDigits,
} from '@/lib/i18n/format';
import { fromIso, toDate, toIso } from '@/ui/use/dates';
import { dateInWords } from './calendars';
import { formatDegrees, formatLength, lengthOf, open } from './geo';
import { t } from './wording';

// Forms and their answers in words, for lists, cards and reading back.

export function childrenOf(node: AnyFormNode): readonly AnyFormNode[] {
    if (node.kind === 'repeat') return node.instances;
    return node.kind === 'group' || node.kind === 'instance' ? node.children : [];
}

/** The questions from here down that apply now, without the rows that only head a table of choices. */
export function questionsIn(node: AnyFormNode): Question[] {
    if (!node.relevant) return [];
    if (node.kind === 'question') return node.appearance.list === 'labels' ? [] : [node];
    return childrenOf(node).flatMap(questionsIn);
}

/** The element of a question on the page, for links that lead to it. */
export const elementOf = (node: AnyFormNode) => `fill-${node.id.replace(/[^\w-]/g, '-')}`;

/** What one entry of a repeat is called: "Household member". */
export function entryName(repeat: Repeat): string {
    return repeat.label?.plain || t('entry');
}

/** What the form calls this entry, such as "Rahima". Where it calls all of them the same: "Household member 2". */
export function entryTitle(entry: RepeatInstance): string {
    const name = entryName(entry.parent);
    const own = entry.label?.plain;
    return own && own !== name ? own : t('entry_title', { label: name, n: entry.position });
}

export function nameOf(node: AnyFormNode): string {
    if (node.kind === 'instance') return entryTitle(node);
    return node.label?.plain || (node.kind === 'repeat' ? t('entry') : node.field.split('/').at(-1)!);
}

/** The rules that cannot be worked out, by what the form calls the question; a field nobody sees by its name. */
export function failedRules(session: FormSession): { readonly name: string; readonly reason: string }[] {
    const rules = session.errors.map(({ path, reason }) => {
        const node = session.find(path);
        return [node ? nameOf(node) : path.split('/').at(-1)!, reason] as const;
    });
    // The same rule in each entry of a repeat is one mistake.
    return Array.from(new Map(rules), ([name, reason]) => ({ name, reason }));
}

/** The words for a chosen value; the value itself when the form no longer has it. */
function choiceName(question: Question, value: string): string {
    return question.choices.find((c) => c.value === value)?.label.plain || value;
}

const plainDate = (iso: string) => {
    const day = fromIso(iso.slice(0, 10));
    return day ? formatDate(toDate(day)) : iso;
};

/** What the form worked out, which it gives as text: 13 as ১৩ to Bangla readers, 2026-12-26 as a date. */
export function workedOut(value: string): string {
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return plainDate(value);
    return /^-?\d+(\.\d+)?$/.test(value) ? toLocalDigits(value) : value;
}

/** An answer as people would say it; empty when there is none. */
export function answerText(question: Question): string {
    if (!question.answered) return '';
    switch (question.type) {
        case 'integer':
        case 'decimal':
        case 'range':
            return formatNumber(question.value ?? 0, {
                maximumFractionDigits: 15,
                useGrouping: question.appearance.thousandsSeparator,
            });
        case 'date':
            return dateInWords(question.value ?? '', question.appearance);
        case 'time':
            return formatTime(new Date(`2000-01-01T${question.value?.slice(0, 8)}`));
        case 'datetime': {
            const at = new Date(question.value ?? '');
            const day = toIso({ y: at.getFullYear(), m: at.getMonth() + 1, d: at.getDate() });
            return `${dateInWords(day, question.appearance)}, ${formatTime(at)}`;
        }
        case 'select_one':
            return choiceName(question, question.value ?? '');
        case 'select_multiple':
        case 'rank':
            return formatList(question.value.map((v) => choiceName(question, v)));
        case 'geopoint':
            return question.value
                ? `${formatDegrees(question.value.lat)}, ${formatDegrees(question.value.lon)}`
                : '';
        case 'geotrace':
        case 'geoshape': {
            const n = open(question.value).length;
            return `${t('points', { n })} · ${formatLength(lengthOf(question.value))}`;
        }
        case 'image':
        case 'audio':
        case 'video':
        case 'file':
            return question.value ? `${t(`a_${question.type}`)} (${formatBytes(question.value.size)})` : '';
        case 'acknowledge':
            return t('acknowledged');
        default:
            if (question.appearance.masked || question.appearance.hidden) return '••••';
            return question.value ?? '';
    }
}

export interface EntryState {
    readonly answers: number;
    readonly missing: number;
    readonly problems: number;
    /** The first few answers, to tell one entry from the next. */
    readonly summary: string;
}

export function entryState(entry: RepeatInstance): EntryState {
    const questions = questionsIn(entry);
    const count = (status: Question['status']) => questions.filter((q) => q.status === status).length;
    const title = entry.label?.plain ?? '';
    const said = questions
        .filter((q) => q.answered)
        .slice(0, 4)
        .map(answerText)
        // The title often holds the first answer.
        .filter((text) => text !== '' && !title.includes(text));
    return {
        answers: count('answered'),
        missing: count('missing'),
        problems: count('problem'),
        summary: said.slice(0, 3).join(' · '),
    };
}

export type Block =
    | { readonly kind: 'node'; readonly node: AnyFormNode }
    | { readonly kind: 'table'; readonly head: Question | null; readonly rows: readonly Question[] };

/** A question with a choice that has left the list stands by itself, where that is said. */
const isRow = (node: AnyFormNode): node is Question =>
    node.kind === 'question' && node.appearance.list !== null && !node.choices.some((c) => c.gone);
const sameChoices = (a: Question, b: Question) =>
    a.type === b.type &&
    a.choices.length === b.choices.length &&
    a.choices.every((c, i) => c.value === b.choices[i]?.value);

/** What stands on a page, with questions that make up one table of choices put together. */
export function blocksOf(nodes: readonly AnyFormNode[]): Block[] {
    const blocks: Block[] = [];
    let table: { kind: 'table'; head: Question | null; rows: Question[] } | null = null;
    for (const node of nodes) {
        if (!node.visible) continue;
        if (!isRow(node)) {
            table = null;
            blocks.push({ kind: 'node', node });
            continue;
        }
        const isHead = node.appearance.list === 'labels';
        const before: Question | null = table ? (table.rows.at(-1) ?? table.head) : null;
        if (!table || isHead || (before && !sameChoices(before, node))) {
            table = { kind: 'table', head: isHead ? node : null, rows: isHead ? [] : [node] };
            blocks.push(table);
        } else table.rows.push(node);
    }
    return blocks;
}

export type Shown = Question | Note;
