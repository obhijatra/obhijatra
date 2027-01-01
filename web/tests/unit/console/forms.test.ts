// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterAll, beforeAll, expect, test } from 'vitest';
import { bring, newest, type Note, sortFiles } from '@/console/areas/forms/bring';
import { readCsv, sheetOf, workbookOf } from '@/console/areas/forms/csv';
import { match, merged, namedIn, placesOf } from '@/console/areas/forms/files';
import { grouped, line } from '@/console/areas/forms/notes';
import { keep, kept } from '@/console/areas/forms/save';
import { changesIn, languageFor, questionsIn } from '@/console/areas/forms/schema';
import { listTable } from '@/console/areas/forms/trial';
import { draftWords, f } from '@/console/areas/forms/words';
import type { Problem } from '@/converter/types';
import type { Field, FormVersionDetail, Schema } from '@/lib/api/types.gen';
import { setLocale } from '@/lib/i18n';
import examples from '../../../../contracts/vectors/spelling.json';

beforeAll(async () => {
    await setLocale('en');
    await Promise.all([f.load(), draftWords.load()]);
});
afterAll(() => setLocale('en'));

const file = (name: string, text = '') => new File([text], name);
const names = (files: readonly { name: string }[]) => files.map((x) => x.name);

test('Text files say by their name which sheet they are', () => {
    expect(sheetOf('survey.csv')).toEqual({ role: 'survey', book: '' });
    expect(sheetOf('Household - choices.csv')).toEqual({ role: 'choices', book: 'Household' });
    expect(sheetOf('tube_wells_SETTINGS.CSV')).toEqual({ role: 'settings', book: 'tube_wells' });
    expect(sheetOf('external_choices.csv')).toEqual({ role: 'external_choices', book: '' });
    expect(sheetOf('villages.csv')).toBeNull();
    expect(sheetOf('survey.xlsx')).toBeNull();
});

test('Text files are read as every program writes them', () => {
    const rows = [
        ['type', 'label'],
        ['note', 'Say "hello",\nthen wait'],
        ['text', ''],
    ];
    expect(readCsv('\uFEFFtype,label\r\nnote,"Say ""hello"",\nthen wait"\r\ntext,\r\n')).toEqual(rows);
    // Excel in Bangla and in many other languages writes semicolons.
    expect(readCsv('type;label\nnote;"Say ""hello"",\nthen wait"\ntext;')).toEqual(rows);
    expect(readCsv('type\tlabel\nnote\t"Say ""hello"",\nthen wait"\ntext\t')).toEqual(rows);

    const book = workbookOf('wells', [
        { role: 'choices', text: 'list_name,name\nyes_no,yes\n,\n' },
        { role: 'survey', text: 'type,name\n\ntext,owner,extra\n' },
    ]);
    expect(book.fileName).toBe('wells.xlsx');
    expect(book.sheets.map((s) => s.role)).toEqual(['survey', 'choices']);
    // Empty rows in the middle count, so that the numbers are those of the spreadsheet.
    expect(book.sheets[0]!.rows).toEqual([{ cells: [] }, { cells: ['text', 'owner', 'extra'] }]);
    expect(book.sheets[0]!.columns).toHaveLength(3);
    expect(book.sheets[1]!.rows).toEqual([{ cells: ['yes_no', 'yes'] }]);
});

test('The form is found among the files that go with it', async () => {
    const xform = file('form.xml', '<?xml version="1.0"?><h:html xmlns:h="http://www.w3.org/1999/xhtml">');
    const list = file('districts.xml', '<root><item/></root>');
    const a = await sortFiles([file('boat.png'), file('visit.xlsx'), file('villages.csv'), list]);
    expect(a.form).toMatchObject({ kind: 'workbook' });
    expect(names(a.others)).toEqual(['boat.png', 'villages.csv', 'districts.xml']);
    expect((await sortFiles([file('Visit.XLSM')])).form).toMatchObject({ kind: 'workbook' });

    const b = await sortFiles([file('boat.png'), xform, list]);
    expect(b.form).toMatchObject({ kind: 'xform', file: xform });
    expect(names(b.others)).toEqual(['boat.png', 'districts.xml']);

    const c = await sortFiles([
        file('Wells - survey.csv'),
        file('Wells - choices.csv'),
        file('villages.csv'),
    ]);
    expect(c.form).toMatchObject({ kind: 'sheets', book: 'Wells' });
    expect(names(c.others)).toEqual(['villages.csv']);

    await expect(sortFiles([file('boat.png')])).rejects.toMatchObject({ code: 'no_form', names: 'boat.png' });
    await expect(sortFiles([file('a.xlsx'), xform])).rejects.toMatchObject({ code: 'two_forms' });
    await expect(sortFiles([file('survey.csv'), file('b_survey.csv')])).rejects.toMatchObject({
        code: 'two_forms',
    });
});

test('An XForm has the letters that the server will keep, however they were typed', async () => {
    const xform = (word: string) =>
        `<h:html xmlns:h="http://www.w3.org/1999/xhtml" xmlns="http://www.w3.org/2002/xforms"><h:head><model>` +
        `<instance><data id="${word}"/></instance><instance id="p" src="jr://file-csv/${word}.csv"/>` +
        `</model></h:head></h:html>`;
    for (const typed of ['হ\u09af\u09bc', 'হ\u09df', 'হ&#2527;', 'হ\u09af&#x9BC;']) {
        const brought = await bringXForm(xform(typed));
        expect(brought.xform).toBe(xform('হ\u09df'));
        expect(namedIn(brought.xform!)).toEqual(['হ\u09df.csv']);
    }
});

const bringXForm = (text: string) =>
    bring({ kind: 'xform', file: new File([text], 'survey.xml') }, { versions: [] }, () => {});

test.each(examples.xml)('An XForm is read as the server keeps it: $name', async ({ typed, kept }) => {
    for (const text of [typed, kept]) expect((await bringXForm(text)).xform).toBe(kept);
});

test('A new version is counted from the highest one', () => {
    expect(newest(['2026122602', '2026122610', '2'])).toBe('2026122610');
    expect(newest(['v3', 'v2'])).toBe('v3');
    expect(newest([])).toBe('');
});

test('An XForm says itself which files it needs', () => {
    const xml =
        '<instance id="v" src="jr://file-csv/villages.csv"/><instance id="l" src="jr://instance/last-saved"/>' +
        '<value form="image">jr://images/rice &amp; oil.png</value><value>jr://images/rice &amp; oil.png</value>';
    expect(namedIn(xml)).toEqual(['villages.csv', 'last-saved', 'rice & oil.png']);
});

test('Files find their place by name, whatever phones made of the name', () => {
    const { fits, others } = match(
        [file('Boat House.PNG'), file('tube-well.jpg'), file('other.png')],
        ['boat_house.png', 'tube-well.jpg', 'villages.csv'],
    );
    expect(names(fits)).toEqual(['boat_house.png', 'tube-well.jpg']);
    expect(names(others)).toEqual(['other.png']);
    expect(
        merged(
            [
                { name: 'a.png', sha256: '1' },
                { name: 'b.png', sha256: '2' },
            ],
            [{ name: 'a.png', list: 'l' }],
        ),
    ).toEqual([
        { name: 'a.png', list: 'l' },
        { name: 'b.png', sha256: '2' },
    ]);
});

const field = (path: string, english: string, more: Partial<Field> = {}): Field =>
    ({
        path,
        kind: 'value',
        type: 'string',
        control: 'input',
        label: english ? { 'English (en)': english, 'Bangla (bn)': `${english} (bn)` } : {},
        ...more,
    }) as Field;
const schema = (fields: Field[], more: Partial<Schema> = {}): Schema =>
    ({
        languages: ['English (en)', 'Bangla (bn)'],
        default_language: 'English (en)',
        fields,
        files: [],
        ...more,
    }) as unknown as Schema;

test('Every file of a form has its state, the missing ones first', () => {
    const draft = {
        schema: schema([], { files: ['a.png', 'b.csv', 'c.csv', 'd.mp3'] }),
        files: [
            { name: 'a.png', size: 12 },
            { name: 'b.csv', list: 'list-1' },
            { name: 'old.png', size: 5 },
        ],
    } as unknown as FormVersionDetail;
    const places = placesOf({ draft, missing: [{ name: 'd.mp3' }] });
    expect(places.map((x) => [x.name, x.state])).toEqual([
        ['d.mp3', 'missing'],
        ['a.png', 'there'],
        ['b.csv', 'list'],
        ['c.csv', 'own'],
        ['old.png', 'unused'],
    ]);
});

const problem = (code: string, more: Partial<Problem> = {}): Problem =>
    ({ severity: 'warning', code, args: {}, ...more }) as Problem;

test('Notes of the converter are kept with a draft and come back in the language of the reader', async () => {
    const note = problem('column_missing_in_language', {
        args: { column: 'label', language: 'Bangla (bn)' },
        at: { sheet: 'survey', row: 1200, column: 'label', cell: 'C1200' },
    } as Partial<Problem>);
    const long = problem('one', { original: 'x'.repeat(2000) });
    const lines = keep([note, { renumbered: '3' }, long]);
    expect(lines.every((s) => s.length <= 1000)).toBe(true);
    const back = kept({ name: 'pyxform', version: '4', warnings: [...lines, 'Written by another program'] });
    expect(back).toHaveLength(4);
    expect(back[0]).toEqual(note);
    expect(back[3]).toBe('Written by another program');

    // A row is a name here: it stands as the spreadsheet shows it.
    expect(line(note).place).toBe('Sheet survey, row 1200, column label (cell C1200)');
    await setLocale('bn');
    expect(line(note).place).toContain('1200');
    await setLocale('en');
    const groups = grouped([{ renumbered: '3' } as Note, note]);
    expect(groups.flatMap((g) => g.lines)).toHaveLength(2);
});

test('A version has the digits of the page and one name, also in what the converter says', async () => {
    const changed = { code: 'version', kind: 'added', args: { value: '2026122701' } } as unknown as Note;
    const same = problem('version_not_changed', { args: { version: '2026122701' } });
    const texts = () => [changed, same].map((note) => line(note as Problem).text);
    expect(texts()).toEqual([
        'The form had no version, so 2026122701 was filled in.',
        'The version “2026122701” is already in use.',
    ]);
    await setLocale('bn');
    const bangla = texts();
    await setLocale('en');
    for (const text of bangla) expect(text).toMatch(/^(?=.*২০২৬১২২৭০১).*সংস্করণ/);
});

test('Changes say what they mean, in the words of the form', () => {
    const before = schema([
        field('income', 'Income', { type: 'int' }),
        field('crop', 'Crop', {
            choices: [
                { value: 'jute', label: { 'English (en)': 'Jute fibre' } },
                { value: 'rice', label: { 'English (en)': 'Rice' } },
            ],
        } as Partial<Field>),
        field('old', 'Old question'),
    ]);
    const now = schema([field('income', 'Income', { type: 'date' }), field('crop', 'Crop')]);
    const changes = changesIn(
        [
            { path: 'old', level: 'safe', code: 'removed' },
            { path: 'crop', level: 'warn', code: 'choice_removed', from: 'jute, maize' },
            { path: 'income', level: 'danger', code: 'type', from: 'int', to: 'date' },
            { path: 'size', level: 'warn', code: 'type_wider', from: 'int', to: 'string' },
            { path: 'who', level: 'danger', code: 'shape', from: 'value', to: 'repeat' },
            { path: 'kids', level: 'danger', code: 'shape', from: 'group', to: 'repeat' },
        ],
        now,
        before,
    );
    const [who, kids] = changes.splice(1, 2);
    expect(who).toMatchObject({ from: 'Question', to: 'Repeat' });
    expect(who!.means).toContain('count the two separately');
    expect(kids!.means).toContain('in rows of their own');
    expect(changes.map((c) => c.level)).toEqual(['danger', 'warn', 'warn', 'safe']);
    expect(changes[0]).toMatchObject({ question: 'Income', from: 'Whole number', to: 'Date' });
    expect(changes[0]!.means).toContain('new name');
    expect(changes[1]!.from).toBe('Jute fibre and maize');
    expect(changes[2]).toMatchObject({ question: 'size' });
    expect(changes[2]!.means).toContain('counts as text');
    expect(changes[3]!.question).toBe('Old question');
});

test('Questions are what people answer, and the language is the reader’s if the form has it', async () => {
    const all = schema([
        field('name', 'Name'),
        field('hello', 'Welcome', { control: 'trigger' }),
        field('age_months', '', { control: '' }),
        field('house', 'House', { kind: 'group', control: '' }),
        field('total', 'Total', { read_only: true }),
    ]);
    expect(questionsIn(all).map((x) => x.path)).toEqual(['name']);
    expect(languageFor(['English (en)', 'Bangla (bn)'], 'Bangla (bn)')).toBe('English (en)');
    await setLocale('bn');
    expect(languageFor(['English (en)', 'Bangla (bn)'], 'English (en)')).toBe('Bangla (bn)');
    expect(languageFor(['English'], 'English')).toBe('English');
    await setLocale('en');
});

test('A shared list becomes the table that a device would build', () => {
    const row = { id: 'v1', label: 'Uttar Char, 2', version: 3, data: { district: 'Kurigram "K"' } };
    expect(listTable([row], ['district', 'constructor'])).toBe(
        'name,label,__version,__trunkVersion,__branchId,district,constructor\n' +
            'v1,"Uttar Char, 2",3,3,trial,"Kurigram ""K""",',
    );
});
