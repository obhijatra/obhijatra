// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { asksFor } from '@/console/areas/builder/model/files';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { named, takenNames } from '@/console/areas/builder/question/media';
import { idOf, sheetOf } from '@/console/areas/builder/model/sheets';
import { book, sheet } from './forms';

// Which files a form names, and which names are left for a new one.

const form = book(
    sheet(
        'survey',
        'type | name | label | media::image::English (en) | media::image::Bangla (bn) | calculation',
        [
            ['text', 'a', 'One', 'image.jpg', 'image.jpg'],
            ['text', 'b', 'Two', 'image_2.jpg', 'bn.jpg'],
            ['select_one_from_file villages.csv', 'c', 'Three'],
            ['calculate', 'd', null, null, null, "pulldata('wells', 'depth', 'id', ${c})"],
        ],
    ),
    sheet('choices', 'list_name | name | label | image', [['yn', 'yes', 'Yes', 'yes.png']]),
);

test('A form asks for a file as long as a cell names it', () => {
    const asked = ['image.jpg', 'bn.jpg', 'yes.png', 'villages.csv', 'wells.csv'];
    expect(asked.filter((name) => !asksFor(form, name))).toEqual([]);
    const others = ['age.jpg', 'image.jp', 'n.jpg', 'lages.csv', 'depths.csv', 'wells.png'];
    expect(others.filter((name) => asksFor(form, name))).toEqual([]);
    const spaced = book(sheet('survey', 'type | name | image', [['text', 'a', 'ছবি ১.jpg']]));
    expect(asksFor(spaced, 'ছবি ১.jpg')).toBe(true);
    expect(asksFor(spaced, '১.jpg')).toBe(true);
    expect(asksFor(spaced, 'বি ১.jpg')).toBe(false);
});

test('A new picture gets no name for which another cell asks, or that a file has had', () => {
    const photo = (name = 'image.jpg') => new File(['new'], name);
    const { id } = outlineOf(form).byName.get('a')![0]!;
    const none = { files: [], had: new Set<string>() };
    const own = { role: 'survey', id, key: 'image' } as const;
    const nameFor = (cells: Parameters<typeof takenNames>[2], file = photo(), session = none) =>
        named(file, takenNames(session, form, cells)).name;
    // The one that is missing here: the cell stays as it is.
    expect(nameFor(own)).toBe('image.jpg');
    expect(nameFor(own, photo('image_2.jpg'))).toBe('image_2_2.jpg');
    // For one language alone, when the other names the same.
    expect(nameFor({ ...own, language: 'English (en)' })).toBe('image_3.jpg');
    expect(nameFor(own, photo(), { files: [], had: new Set(['image.jpg']) })).toBe('image_3.jpg');
    expect(nameFor({ ...own, id: outlineOf(form).byName.get('c')![0]!.id })).toBe('image_3.jpg');
    const choice = idOf(sheetOf(form, 'choices')!.rows[0]!);
    expect(nameFor({ role: 'choices', id: choice, key: 'image' }, photo('yes.png'))).toBe('yes.png');
    expect(nameFor({ role: 'choices', id: choice, key: 'image' })).toBe('image_3.jpg');
});
