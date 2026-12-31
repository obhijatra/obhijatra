// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type ConverterKey, describe, type Sentence } from '@/converter/sentences';
import type { Change, Place, Problem } from '@/converter/types';
import { formatList } from '@/lib/i18n';
import type { Note } from './bring';
import { versionText } from './form';
import { converted, f } from './words';

// What the converter noticed, as sentences and in the groups people read them in.

export interface Line {
    /** Where in the spreadsheet: "Sheet survey, row 12, column type". */
    place?: string | undefined;
    text: string;
    /** What to do about it. */
    fix?: string | undefined;
}

export type Group = 'error' | 'warning' | 'hint' | Change['kind'];

const isProblem = (note: Note): note is Problem => 'severity' in note;

/** The groups that have something in them, the ones to look at first. */
export function grouped(notes: readonly (Note | string)[]): { group: Group; lines: Line[] }[] {
    const order: Group[] = ['error', 'warning', 'refused', 'ignored', 'converted', 'kept', 'added', 'hint'];
    const all = new Map<Group, Line[]>(order.map((g) => [g, []]));
    for (const note of notes) {
        if (typeof note === 'string') all.get('warning')!.push({ text: note });
        else if ('renumbered' in note)
            all.get('added')!.push({ text: f('renumbered', { version: versionText(note.renumbered) }) });
        else if (isProblem(note)) all.get(note.severity)!.push(line(note));
        else all.get(note.kind)?.push(line(note));
    }
    return order.flatMap((group) => (all.get(group)!.length ? [{ group, lines: all.get(group)! }] : []));
}

export const groupName = (group: Group): string =>
    converted(
        group === 'error' || group === 'warning' || group === 'hint' ? `severity_${group}` : `kind_${group}`,
    );

/** How a group looks in a <NoteList>. */
export const toneOf = (group: Group): 'error' | 'warning' | 'hint' | 'plain' =>
    group === 'ignored'
        ? 'warning'
        : group === 'error' || group === 'warning' || group === 'hint'
          ? group
          : 'plain';

/** What is wrong and what to do about it, without the place. */
export function sentencesOf(note: Problem | Change): { text: string; fix: string } {
    const { what, suggestion, fix } = describe(note);
    return {
        text: [say(what), suggestion && say(suggestion)].filter(Boolean).join(' '),
        fix: fix ? say(fix) : '',
    };
}

export function line(note: Problem | Change): Line {
    const { text: what, fix } = sentencesOf(note);
    const also = 'also' in note ? (note.also ?? []) : [];
    const more = also.slice(0, 8).map((p) => p.cell ?? placeOf(p));
    const text = [
        what,
        more.length > 0 && f('also_at', { cells: formatList(more), more: also.length - more.length }),
    ];
    return {
        place: note.at && placeOf(note.at),
        text: text.filter(Boolean).join(' '),
        fix: fix || undefined,
    };
}

/** Where the converter names a version, which has the digits of the page as everywhere else. */
const VERSIONS: Partial<Record<ConverterKey, string>> = {
    change_version: 'value',
    problem_version_not_changed: 'version',
};

/** A message that a newer version of the website has no words for any more shows its code. */
function say({ key, args }: Sentence): string {
    if (!converted.has(key)) return (key as string).replace(/^(problem|change)_/, '');
    const name = VERSIONS[key];
    return converted(key, name ? { ...args, [name]: versionText(String(args[name])) } : args);
}

function placeOf({ question, ...place }: Place): string {
    return question ? f('place_question', { question, place: cellOf(place) }) : cellOf(place);
}

function cellOf({ sheet, row, column, cell }: Place): string {
    // Row numbers are names here: people look for them in the spreadsheet, which shows 0 to 9.
    if (row !== undefined && column)
        return f(cell ? 'place_cell' : 'place_column_row', {
            sheet,
            row: String(row),
            column,
            cell: cell ?? '',
        });
    if (row !== undefined) return f('place_row', { sheet, row: String(row) });
    return column ? f('place_column', { sheet, column }) : f('place_sheet', { sheet });
}
