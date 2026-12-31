// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { clipIn, giveClip } from '@/console/areas/builder/copying';
import { type Clip, clipOf } from '@/console/areas/builder/model/clipboard';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { book, sheet } from './forms';

// What one tab puts into the clipboard and another one reads from it.

const KIND = 'application/x-obhijatra-questions';
/** The clipboard with only our own kind in it, so that nothing can be read from the plain text. */
const holding = (text: string) =>
    ({ getData: (kind: string) => (kind === KIND ? text : '') }) as unknown as DataTransfer;
function copied(clip: Clip): string {
    const kinds = new Map<string, string>();
    const clipboardData = { setData: (kind: string, text: string) => kinds.set(kind, text) };
    giveClip({ clipboardData, preventDefault() {} } as unknown as ClipboardEvent, clip);
    return kinds.get(KIND)!;
}

const form = book(
    sheet('survey', 'type | name | label | default | hint', [
        ['select_one crop', 'crop', 'Which crop?'],
        ['integer', 'plots', 'How many plots?', { t: 'number', v: '1' }, 'All'],
        [
            'date',
            'since',
            'Since?',
            { t: 'date', v: '2026-01-01', shown: '01/01/26', n: 46023, fmt: 'dd/mm/yy' },
        ],
        ['text', 'sum', { t: 'text', v: 'Sum', f: '=C2' }],
    ]),
    sheet('choices', 'list_name | name | label', [['crop'], ['crop']]),
);

test('Copied questions arrive whole: empty cells, numbers, dates and choices without a wording', () => {
    const clip = clipOf(
        form,
        outlineOf(form).all.map((item) => item.id),
    );
    expect(clipIn(holding(copied(clip)))).toEqual(clip);
});

test('What another website writes under our name is taken only when it is one', () => {
    const none = { headers: [], rows: [] };
    const clip = (cell: unknown) => ({
        rows: { headers: ['type', 'name'], rows: [['text', cell]] },
        choices: none,
        external: none,
    });
    expect(clipIn(holding(JSON.stringify(clip({ t: 'number', v: '1' }))))).not.toBeNull();
    for (const bad of [
        1,
        ['a'],
        { t: 'number' },
        { t: 'other', v: '1' },
        { t: 'text', v: 1 },
        { t: 'text', v: 'x', shown: 1 },
        // A copy never has a formula.
        { t: 'text', v: 'x', f: '=1' },
    ])
        expect(clipIn(holding(JSON.stringify(clip(bad))))).toBeNull();
    const { external: _, ...old } = clip('a');
    expect(clipIn(holding(JSON.stringify(old)))).toBeNull();
    expect(clipIn(holding('{'))).toBeNull();
});
