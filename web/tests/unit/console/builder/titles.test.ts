// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, it } from 'vitest';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { oneLine, wordingOf } from '@/console/areas/builder/titles';

it.each([
    ['# About **you**', 'About you'],
    ['What is *her* name?', 'What is her name?'],
    ['Is ${full_name} at home?', 'Is [full_name] at home?'],
    ['Last time: ${last-saved#village}', 'Last time: [village]'],
    ['<span style="color:red">Stop</span> here', 'Stop here'],
    ['One\n\n- two\n- three', 'One two three'],
    ['See [the guide](https://example.org)', 'See the guide'],
    // Signs that mean nothing stay.
    ['2 * 3 * 4 = ?', '2 * 3 * 4 = ?'],
    ['the_long_name', 'the_long_name'],
    ['Height < 5 and > 2', 'Height < 5 and > 2'],
    ['**আপনার** নাম কী?', 'আপনার নাম কী?'],
])('%j reads as %j on one line', (wording, line) => {
    expect(oneLine(wording)).toBe(line);
});

it('A question without a translation is called by its wording in another language', () => {
    const book = {
        schema: 'obhijatra-workbook/1' as const,
        sheets: [
            {
                name: 'survey',
                role: 'survey' as const,
                columns: ['type', 'name', 'label::English', 'label::Bangla (bn)'].map((header) => ({
                    header,
                })),
                rows: [
                    { cells: ['text', 'a', 'Name', 'নাম'] },
                    { cells: ['text', 'b', 'Age'] },
                    { cells: ['text', 'c'] },
                ],
            },
        ],
    };
    const { all } = outlineOf(book);
    expect(all.map((item) => wordingOf(book, item, 'Bangla (bn)'))).toEqual(['নাম', 'Age', '']);
    expect(all.map((item) => wordingOf(book, item, 'English'))).toEqual(['Name', 'Age', '']);
});
