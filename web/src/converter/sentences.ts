// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../strings/converter.en.json';
import type { Change, MessageArguments, Place, Problem } from './types';

export type ConverterKey = keyof typeof en;

/** A key of strings/converter.<language>.json with the values its text needs. */
export interface Sentence {
    key: ConverterKey;
    args: MessageArguments;
}

/** What to show for a problem or a change, in the order people should read it. */
export interface Description {
    /** The sheet and the cell; missing when the message is about the whole form. */
    place?: Sentence;
    what: Sentence;
    /** "Did you mean …?" */
    suggestion?: Sentence;
    fix?: Sentence;
}

export function describe(message: Problem | Change): Description {
    const { code, args, at } = message;
    const isProblem = 'severity' in message;
    const description: Description = {
        what: { key: `${isProblem ? 'problem' : 'change'}_${code}` as ConverterKey, args },
    };
    if (at) description.place = placeOf(at);
    if (args.suggestion !== undefined) description.suggestion = { key: 'did_you_mean', args };
    if (isProblem) description.fix = { key: `problem_${code}_fix` as ConverterKey, args };
    return description;
}

function placeOf({ sheet, row, cell }: Place): Sentence {
    if (cell) return { key: 'place_cell', args: { sheet, cell } };
    // Row numbers are names, not amounts, so they get no thousands separator.
    if (row !== undefined) return { key: 'place_row', args: { sheet, row: String(row) } };
    return { key: 'place_sheet', args: { sheet } };
}
