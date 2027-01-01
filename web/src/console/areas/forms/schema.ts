// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Change, Field, Schema } from '@/lib/api/types.gen';
import { formatList, locale } from '@/lib/i18n';
import { changed, f } from './words';

// What a form asks, in the reader's words instead of the names in the spreadsheet.

/** The language of a form that suits the reader: "Bangla (bn)" for bn, else the form's own first. */
export function languageFor(languages: readonly string[], first: string): string {
    return languages.find((l) => l === locale.value || l.endsWith(`(${locale.value})`)) ?? first;
}

/** A wording in the language that suits the reader, or in the form's own. */
export function textIn(text: Record<string, string> | undefined, schema: Schema): string {
    const all = text ?? {};
    const own = all[languageFor(schema.languages, schema.default_language)];
    return (own || all[schema.default_language] || Object.values(all).find(Boolean)) ?? '';
}

/** The question at a path, or its name when it has no wording, such as a calculation. */
export function questionAt(path: string, schema: Schema | null): string {
    const field = schema?.fields.find((x) => x.path === path);
    return (field && schema && textIn(field.label, schema)) || (path.split('/').at(-1) ?? path);
}

/** The questions somebody answers; notes, groups and what the form works out are none. */
export const questionsIn = (schema: Schema | null): Field[] =>
    (schema?.fields ?? []).filter(
        (x) => x.kind === 'value' && !x.meta && x.control && x.control !== 'trigger' && !x.read_only,
    );

/**
 * Those that can have an answer before anybody has begun: a group that repeats has no place for one before somebody
 * adds an entry, and a file is no answer that one can write down.
 */
export function questionsOnce(schema: Schema | null): Field[] {
    const repeats = (schema?.fields ?? []).filter((x) => x.kind === 'repeat').map((x) => `${x.path}/`);
    return questionsIn(schema).filter(
        (x) => x.control !== 'upload' && !repeats.some((r) => x.path.startsWith(r)),
    );
}

export interface Changed {
    level: 'danger' | 'warn' | 'safe';
    question: string;
    /** Its name in the spreadsheet, shown beside the wording. */
    path: string;
    what: string;
    /** What that means for answers there are already. */
    means?: string | undefined;
    from?: string | undefined;
    to?: string | undefined;
}

const KIND_CODES = ['type', 'type_wider', 'shape'];
const MEANINGS = ['type', 'type_wider', 'shape', 'moved', 'choice_removed', 'removed'] as const;

/** What a change means for answers there are already. */
function meaningOf({ code, from, to }: Change): string | undefined {
    if (code === 'type_wider' && to === 'string') return f('means_type_text');
    if (code === 'shape' && from !== 'value' && to !== 'value') return f('means_shape_group');
    const known = MEANINGS.find((m) => m === code);
    return known && f(`means_${known}`);
}

/** The changes of a draft, the dangerous ones first and otherwise in the order of the form. */
export function changesIn(changes: readonly Change[], now: Schema | null, before: Schema | null): Changed[] {
    const order = ['danger', 'warn', 'safe'];
    return changes
        .map((c): Changed => {
            const say = (value: string | undefined) =>
                value && (KIND_CODES.includes(c.code) ? kindName(value) : value);
            return {
                level: c.level as Changed['level'],
                question: questionAt(c.path, c.code === 'removed' ? before : now),
                path: c.path,
                what: changed.has(c.code) ? changed(c.code) : c.code,
                means: meaningOf(c),
                from: (c.code === 'choice_removed' ? choicesAt(c, before) : say(c.from)) || undefined,
                to: say(c.to) || undefined,
            };
        })
        .sort((a, b) => order.indexOf(a.level) - order.indexOf(b.level));
}

/** The wording of the choices that are named by their values, "good, dry". */
function choicesAt({ path, from = '' }: Change, schema: Schema | null): string {
    const choices = schema?.fields.find((x) => x.path === path)?.choices ?? [];
    const names = from.split(', ').map((value) => {
        const choice = choices.find((c) => c.value === value);
        return (choice && textIn(choice.label, schema!)) || value;
    });
    return formatList(names);
}

/** "Whole number" for int, "Group" for group, and so on. */
export function kindName(type: string): string {
    const key = `kind_${type.toLowerCase()}`;
    return f.has(key) ? f(key) : type;
}
