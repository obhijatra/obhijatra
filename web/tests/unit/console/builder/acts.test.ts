// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { nextTick } from 'vue';
import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import type { Workbook } from '@/converter/types';
import { createActs } from '@/console/areas/builder/acts';
import { createEditor } from '@/console/areas/builder/editor';
import { clipOf } from '@/console/areas/builder/model/clipboard';
import { idOf, sheetOf } from '@/console/areas/builder/model/sheets';
import { builderWords } from '@/console/areas/builder/words';
import { common } from '@/lib/i18n';
import { closeSnack, snack } from '@/ui/snackbar';
import { book, drawn, id, sheet, table } from './forms';

beforeAll(() => Promise.all([common.load(), builderWords.load()]));
beforeEach(closeSnack);

/** A visit, with a repeated group in a group, a cell with a formula, and a column that nobody knows. */
const visit = (): Workbook =>
    book(
        sheet(
            'survey',
            'type | name | label::Bangla (bn) | relevant | our notes',
            [
                ['text', 'village', 'গ্রামের নাম কী?', null, 'ask first'],
                ['begin group', 'home', 'বাড়ি'],
                ['integer', 'rooms', { v: '3', t: 'number', f: '=A1+2' }, null, { v: 'TRUE', t: 'boolean' }],
                ['begin repeat', 'people', 'সদস্য'],
                ['text', 'person', 'নাম', "${village} != ''"],
                ['end repeat'],
                ['end group'],
                ['note', 'thanks', 'ধন্যবাদ', '${rooms} > 3'],
            ],
            { widths: [12, 20] } as never,
        ),
        sheet('settings', 'form_title | our_code', [['পরিদর্শন', 'X-7']]),
        sheet('other' as never, 'anything', [['stays']]),
    );

function start(form = visit()) {
    const editor = createEditor(form);
    editor.language = 'Bangla (bn)';
    const acts = createActs(editor, (one) => (editor.open = one));
    const ids = (...names: string[]) => names.map((name) => id(editor.book, name));
    const has = (one: number | null | undefined) =>
        one === null || one === undefined ? one : editor.outline.byId.get(one)?.name;
    return { editor, acts, ids, has };
}

/** Everything but the rows of the survey is the very same, and so is every row that did not change. */
function onlySurveyChanged(before: Workbook, after: Workbook, changed = 0) {
    expect(after.sheets.filter((s) => s.role !== 'survey')).toEqual(
        before.sheets.filter((s) => s.role !== 'survey'),
    );
    const [was, now] = [sheetOf(before, 'survey')!, sheetOf(after, 'survey')!];
    expect({ ...now, rows: [] }).toEqual({ ...was, rows: [] });
    const known = new Set(was.rows);
    expect(now.rows.filter((row) => !known.has(row))).toHaveLength(changed);
}

describe('Adding', () => {
    it('puts the first question into an empty form and opens it', () => {
        const { editor, acts, has } = start(book(sheet('survey', 'type | name | label::Bangla (bn)', [])));
        acts.askType();
        expect(acts.adding).toEqual({ item: undefined, inside: false });
        acts.add('integer');
        expect(acts.adding).toBeNull();
        expect(editor.outline.all).toHaveLength(1);
        expect(editor.item?.type).toBe('integer');
        expect(has(editor.open)).toBeTruthy();
    });
    it.each([
        ['below the open question', 'village', false, [undefined, 'village']],
        ['into an open group, at its end', 'home', false, ['home', 'people']],
        ['behind a folded group', 'home', true, [undefined, 'home']],
        ['to the end when nothing is open', null, false, [undefined, 'thanks']],
    ])('goes %s', (_, at, fold, there) => {
        const { editor, acts, ids } = start();
        if (fold) acts.fold(ids('home')[0]!, true);
        editor.open = at === null ? null : ids(at)[0]!;
        acts.askType();
        acts.add('text');
        const item = editor.item!;
        const beside = item.parent?.children ?? editor.outline.items;
        expect([item.parent?.name, beside[beside.indexOf(item) - 1]?.name]).toEqual(there);
    });
    it('names a place by what stands above it', () => {
        const { acts, ids, has } = start();
        const [home, rooms, people] = ids('home', 'rooms', 'people');
        acts.askType({ parent: home!, before: people! });
        expect([has(acts.adding?.item?.id), acts.adding?.inside]).toEqual(['rooms', false]);
        acts.askType({ parent: home!, before: rooms! });
        expect([has(acts.adding?.item?.id), acts.adding?.inside]).toEqual(['home', true]);
        acts.askType({ parent: null, before: null });
        expect([has(acts.adding?.item?.id), acts.adding?.inside]).toEqual(['thanks', false]);
    });
    it('shows the new question also when its group was folded or a search hid it', () => {
        const { editor, acts, ids } = start();
        acts.fold(ids('people')[0]!, true);
        acts.search = 'thanks';
        acts.askType({ parent: ids('people')[0]!, before: null });
        acts.add('text');
        expect(acts.search).toBe('');
        expect(acts.lines.some((line) => line.item.id === editor.open)).toBe(true);
    });
});

describe('Moving', () => {
    it('takes a repeated group with all that is in it, and nothing else changes', () => {
        const { editor, acts, ids } = start();
        const before = editor.book;
        acts.step(ids('people'), 'out');
        expect(drawn(editor.book)).toEqual([
            'text village',
            'begin_group home',
            '. integer rooms',
            'begin_repeat people',
            '. text person',
            'note thanks',
        ]);
        onlySurveyChanged(before, editor.book);
        expect(acts.said).toContain('সদস্য');
        acts.undo();
        expect(editor.book).toBe(before);
        acts.redo();
        expect(editor.outline.items.map((item) => item.name)).toEqual([
            'village',
            'home',
            'people',
            'thanks',
        ]);
    });
    it('says so when there is no way further, and changes nothing', () => {
        const { editor, acts, ids } = start();
        const before = editor.book;
        acts.step(ids('village'), 'up');
        expect(acts.said).not.toBe('');
        const once = acts.said;
        acts.step(ids('village'), 'up');
        // Screen readers are quiet when nothing is different.
        expect(acts.said).not.toBe(once);
        expect(editor.book).toBe(before);
        expect(editor.canUndo).toBe(false);
    });
    it('refuses to put a group into itself', () => {
        const { editor, acts, ids } = start();
        const before = editor.book;
        acts.move(ids('home'), { parent: ids('people')[0]!, before: null });
        expect(editor.book).toBe(before);
    });
    it('opens the group into which it moves with the keys', () => {
        const { editor, acts, ids } = start();
        const [home, village] = ids('home', 'village');
        acts.fold(home!, true);
        acts.move([village!], { parent: home!, before: null });
        expect(acts.lines.some((line) => line.item.id === village)).toBe(true);
        expect(editor.outline.byId.get(village!)?.parent?.name).toBe('home');
    });
});

describe('Cutting and pasting', () => {
    it('moves what was cut in the form: the same rows with the same numbers, formulas and notes', async () => {
        const { editor, acts, ids } = start();
        const before = editor.book;
        const [rooms, thanks] = ids('rooms', 'thanks');
        const row = sheetOf(before, 'survey')!.rows[2];
        acts.copied([rooms!], true);
        expect(acts.cut).toEqual(new Set([rooms]));
        await acts.paste(thanks!, clipOf(before, [rooms!]));
        expect(acts.cut.size).toBe(0);
        expect(sheetOf(editor.book, 'survey')!.rows.at(-1)).toBe(row);
        expect(idOf(sheetOf(editor.book, 'survey')!.rows.at(-1)!)).toBe(rooms);
        // The condition of the other question still names it.
        expect(table(editor.book).filter((line) => line.includes('${rooms}'))).toHaveLength(1);
        onlySurveyChanged(before, editor.book);
    });
    it('pastes what was copied since, not what was cut before', async () => {
        const { editor, acts, ids } = start();
        const [village, rooms, thanks] = ids('village', 'rooms', 'thanks');
        acts.copied([rooms!], true);
        await acts.paste(thanks!, clipOf(editor.book, [village!]));
        expect(editor.outline.items.map((item) => item.name).slice(0, 3)).toEqual([
            'village',
            'home',
            'thanks',
        ]);
        expect(editor.outline.items).toHaveLength(4);
        expect(editor.outline.byId.get(rooms!)?.parent?.name).toBe('home');
    });
    it('gives a copy a name of its own and selects all when there are several', async () => {
        const { editor, acts, ids, has } = start();
        await acts.paste(null, clipOf(editor.book, ids('village', 'thanks')));
        const names = editor.outline.all.map((item) => item.name);
        expect(new Set(names).size).toBe(names.length);
        expect([...acts.chosen].map(has)).toEqual(editor.outline.items.slice(-2).map((item) => item.name));
        expect(snack.value?.text).toContain('2');
    });
    it('says which language of another form stays out, because this one does not have it', async () => {
        const { editor, acts, ids } = start();
        const other = book(
            sheet('survey', 'type | name | label::Bangla (bn) | label::French (fr)', [
                ['text', 'well', 'নলকূপ', 'Puits'],
            ]),
        );
        await acts.paste(ids('village')[0]!, clipOf(other, [id(other, 'well')]));
        expect(snack.value?.text).toContain('without the wording in French (fr)');
        expect(table(editor.book).join()).not.toContain('Puits');
    });
    it('says that there is nothing to paste', async () => {
        const { editor, acts } = start();
        const before = editor.book;
        await acts.paste(null, null);
        expect(editor.book).toBe(before);
        expect(snack.value?.text).toBeTruthy();
    });
});

describe('Deleting', () => {
    it('goes on with what stands next, says what still needs it, and gives it back', async () => {
        const { editor, acts, ids, has } = start();
        const before = editor.book;
        editor.open = ids('village')[0]!;
        acts.remove(ids('village'));
        expect(has(editor.open)).toBe('home');
        expect(has(acts.goal?.id)).toBe('home');
        // The condition of "person" names it.
        expect(snack.value?.text).toMatch(/one place/);
        snack.value!.action!.run();
        expect(editor.book).toBe(before);
        expect(has(editor.open)).toBe('village');
        await nextTick();
        expect(snack.value).toBeNull();
    });
    it('takes a group with everything in it, and what stood before when nothing follows', () => {
        const { editor, acts, ids, has } = start();
        acts.choose(ids('home', 'person', 'thanks'));
        acts.remove(acts.about(ids('home')[0]!));
        expect(drawn(editor.book)).toEqual(['text village']);
        expect(has(acts.goal?.id)).toBe('village');
        expect(acts.chosen.size).toBe(0);
    });
    it('leaves an empty form in the end', () => {
        const { editor, acts } = start();
        editor.open = editor.outline.items[0]!.id;
        acts.remove(editor.outline.items.map((item) => item.id));
        expect(editor.outline.all).toEqual([]);
        expect(editor.open).toBeNull();
    });
});

it('Puts questions into a group and takes the group away again: the rows are the same ones', () => {
    const { editor, acts, ids } = start();
    const before = editor.book;
    acts.wrap(ids('home', 'thanks'), 'group');
    expect(editor.item?.children.map((item) => item.name)).toEqual(['home', 'thanks']);
    onlySurveyChanged(before, editor.book, 2);
    acts.unwrap(editor.open!);
    expect(table(editor.book)).toEqual(table(before));
    onlySurveyChanged(before, editor.book);
});

it('Finds by wording, by name and by the type, also in folded groups', () => {
    const { acts, ids } = start();
    acts.fold(ids('home')[0]!, true);
    const shown = (search: string) => {
        acts.search = search;
        return acts.lines.map((line) => line.item.name);
    };
    expect(shown('গ্রাম')).toEqual(['village']);
    expect(shown('PERSON')).toEqual(['home', 'people', 'person']);
    expect(shown('whole number')).toEqual(['home', 'rooms']);
    expect(shown('nothing like it')).toEqual([]);
    expect(shown('')).toEqual(['village', 'home', 'thanks']);
});

it('A form with an end that has no beginning can be repaired: the end is a line that can be deleted', () => {
    const form = book(
        sheet('survey', 'type | name | label', [
            ['text', 'a', 'A'],
            ['end group'],
            ['begin group', 'g', 'G'],
            ['text', 'b', 'B'],
        ]),
    );
    const { editor, acts } = start(form);
    const stray = acts.lines.find((line) => line.item.kind === 'stray')!;
    acts.remove([stray.item.id]);
    expect(table(editor.book)).toEqual([
        'type | name | label',
        'text | a | A',
        'begin group | g | G',
        'text | b | B',
    ]);
    acts.duplicate([editor.outline.byName.get('b')![0]!.id]);
    expect(editor.outline.all.filter((item) => item.parent?.name === 'g')).toHaveLength(2);
});
