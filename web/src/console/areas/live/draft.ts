// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomId } from '@/lib/uuid';
import type { LiveContent, LiveDraft, LiveInteraction, LiveOption, LivePart } from '@/lib/api/types.gen';
import { toLatinDigits } from '@/lib/i18n/format';
import { copyOf, PART_KINDS } from '@/polls/room';
import { letters } from '@/polls/value';
import { h } from './words';

// A poll while it is being written: what a new one starts with, and what is still missing.

export const newOption = (): LiveOption => ({ id: randomId(), text: '' });

/** The lines of a list from a document or a message, without its bullets or its numbers 1, 2, 3. */
export function listIn(text: string): string[] {
    const lines = text
        .split(/\r?\n/)
        .map((l) => l.trim())
        .filter(Boolean);
    const BULLET = /^[-*–•‣▪◦·]\s+(?=\S)/;
    const NUMBER = /^(\d+)[.)।]\s*(?=\S)/;
    if (lines.every((l) => BULLET.test(l))) return lines.map((l) => l.replace(BULLET, ''));
    const plain = lines.map(toLatinDigits);
    if (lines.length > 1 && plain.every((l, i) => Number(NUMBER.exec(l)?.[1]) === i + 1))
        return lines.map((l, i) => l.slice(NUMBER.exec(plain[i]!)![0].length));
    return lines;
}

/** The content that a new poll or question of a kind begins with. */
export function newContent(kind: string): LiveContent {
    switch (kind) {
        case 'choice':
            return { options: [newOption(), newOption(), newOption()], min: 1, max: 1 };
        case 'ranking':
            return { options: [newOption(), newOption(), newOption()] };
        case 'words':
            return { length: 25, entries: 3 };
        case 'text':
            return { length: 300 };
        case 'rating':
            return { steps: 5, look: 'stars' };
        case 'ideas':
            return { length: 300, entries: 10, reactions: true, sort: 'new', groups: [] };
        case 'questions':
            return {
                length: 300,
                moderated: true,
                replies: 'hosts',
                labels: [],
                asking: true,
                voting: true,
            };
        case 'quiz':
            return { parts: [newPart('quiz')], speed: true, board: 'each' };
        case 'survey':
            return { parts: [newPart('choice')], intro: '' };
    }
    return {};
}

/** A question of a quiz, or one of a survey with its kind. */
export function newPart(kind: string): LivePart {
    if (kind === 'quiz')
        return { id: randomId(), title: '', seconds: 20, options: [newOption(), newOption(), newOption()] };
    return { id: randomId(), kind, title: '', ...newContent(kind) };
}

export const newDraft = (kind: string): LiveDraft => ({
    kind,
    title: kind === 'questions' ? h('questions_title') : '',
    picture: '',
    results: 'shown',
    content: newContent(kind),
});

/** A poll that can be a question of a survey: nobody has seen it yet, and it has no right answer. */
export const gatherable = (i: LiveInteraction): boolean =>
    i.state === 'draft' &&
    (PART_KINDS as readonly string[]).includes(i.kind) &&
    !i.content.options?.some((o) => o.correct);

/**
 * Whether a survey of these polls keeps its results to the hosts at first. Texts in a survey do not wait until a host
 * has looked at each one, so whoever wanted that, or hid the results, has to show them on purpose.
 */
export const keptBack = (polls: readonly LiveInteraction[]): boolean =>
    polls.some((p) => p.results === 'hidden' || !!p.content.moderated);

/** One survey with several polls as its questions. */
export function surveyOf(title: string, polls: readonly LiveInteraction[]): LiveDraft {
    const parts = polls.map(({ kind, title, picture, content }): LivePart => {
        const { stays: _, picture_first: _first, length, ...rest } = copyOf(content);
        // Texts in a survey are read by hosts and are no entries that others answer to.
        const own = kind === 'text' ? {} : rest;
        return {
            id: randomId(),
            kind,
            title,
            ...(picture && { picture }),
            ...(length && { length }),
            ...own,
        };
    });
    const results = keptBack(polls) ? 'hidden' : 'shown';
    return { kind: 'survey', title, picture: '', results, content: { parts, intro: '' } };
}

/** Everything in order is 0 here, so that it stays everything when an option comes or goes. */
const ranked = <T extends LiveContent>(x: T): T =>
    x.rank && x.rank >= (x.options?.length ?? 0) ? { ...x, rank: 0 } : x;
/** Both a poll and each of its questions. */
const throughout = (c: LiveContent, change: <T extends LiveContent>(x: T) => T): LiveContent => ({
    ...change(c),
    ...(c.parts && { parts: c.parts.map(change) }),
});

/** A poll that exists, as it is sent when it is saved. */
export function draftOf(i: LiveInteraction): LiveDraft {
    const { kind, title, picture = '', results, content } = i;
    const draft = { kind, title, picture, results, content: throughout(content, ranked) };
    return JSON.parse(JSON.stringify(draft)) as LiveDraft;
}

/**
 * What is saved: what hosts change with a button while the poll runs, such as whether people see the results, is as
 * it is now, unless it was changed on the page for the wording.
 */
export function withStepsOf(draft: LiveDraft, before: LiveInteraction, now: LiveInteraction): LiveDraft {
    const { asking, voting, sort } = now.content;
    return {
        ...draft,
        results: draft.results === before.results ? now.results : draft.results,
        content: {
            ...draft.content,
            ...(draft.kind === 'questions' && { asking: !!asking, voting: !!voting }),
            ...(sort && now.state !== 'draft' && { sort }),
        },
    };
}

type Fixed = ReadonlySet<string> | undefined;

/** The options without the lines that nobody has written in, as long as two are left. */
function written(all: LiveOption[], fixed: Fixed): LiveOption[] {
    const some = all.filter((o) => o.text.trim() || o.picture || o.correct || fixed?.has(o.id));
    return some.length < 2 ? all : some;
}

/** Nobody can choose more than there is. */
function within<T extends LiveContent>(x: T): T {
    if (!x.max) return x;
    const max = Math.max(1, Math.min(x.max, (x.options?.length ?? 0) + (x.other ? 1 : 0)));
    return { ...x, max, min: Math.min(x.min ?? 1, max) };
}

/** A poll without the empty lines of its lists of options, and with numbers that fit what is left. */
export function withoutBlanks(draft: LiveDraft, fixed?: Fixed): LiveDraft {
    const less = <T extends LiveContent>(x: T): T =>
        x.options ? ranked(within({ ...x, options: written(x.options, fixed) })) : x;
    return { ...draft, content: throughout(draft.content, less) };
}

type Problems = Record<string, string | undefined>;

function options(at: string, all: readonly LiveOption[] | undefined, into: Problems): void {
    all?.forEach((o, i) => {
        if (!o.text.trim() && !o.picture) into[`${at}options.${i}.text`] = h('option_needed');
        else if (letters(o.text) > 200) into[`${at}options.${i}.text`] = h('too_long', { n: 200 });
    });
    if ((all?.length ?? 0) < 2) into[`${at}options`] = h('options_two');
}

function title(at: string, text: string, into: Problems): void {
    if (!text.trim()) into[`${at}title`] = h('title_needed');
    else if (letters(text) > 300) into[`${at}title`] = h('too_long', { n: 300 });
}

/** What is still wrong with a poll, by the names of the fields that the server uses. */
export function problems(draft: LiveDraft): Problems {
    const out: Problems = {};
    title('', draft.title, out);
    const c = draft.content;
    if (draft.kind === 'choice' || draft.kind === 'ranking') options('content.', c.options, out);
    if (draft.kind === 'quiz' || draft.kind === 'survey') {
        c.parts?.forEach((p, i) => {
            const at = `content.parts.${i}.`;
            title(at, p.title, out);
            if (draft.kind === 'quiz' || p.kind === 'choice' || p.kind === 'ranking')
                options(at, p.options, out);
            if (draft.kind === 'quiz' && !out[`${at}options`] && !p.options?.some((o) => o.correct))
                out[`${at}options`] = h('correct_needed');
        });
        if (!c.parts?.length) out['content.parts'] = h('parts_needed');
    }
    for (const name of ['groups', 'labels'] as const)
        c[name]?.forEach((l, i) => {
            if (!l.name.trim()) out[`content.${name}.${i}.name`] = h('topic_needed');
        });
    return out;
}
