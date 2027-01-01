// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { unzipSync } from 'fflate';
import { describe, expect, it } from 'vitest';
import type { Field } from '@/lib/api/types.gen';
import type { Opened } from '@/console/areas/data/opened/find';
import { clockSerial, daySerial, momentSerial } from '@/console/areas/data/opened/serial';
import { columnName, CsvFiles, guard, Workbook } from '@/console/areas/data/opened/sheets';
import { type Look, rowsOf, stamp, type Table, tablesOf } from '@/console/areas/data/opened/tables';
import { ZipFile } from '@/console/areas/data/opened/zip';
import { household, householdWith, opened, twoRead, twoShapes, unions, worked } from './household';

// The records and the files are those of the server's TestCSV (package export, export_test.go): a
// table must not look different because it was made in the browser.
const rina = opened('a', {
    start: '2026-12-20T09:15:00.000+06:00',
    name: 'রিনা, "বড়"',
    district: '=cmd()',
    visit: { date: '2026-12-20', age: 41, income: '10.50', water: 'yes', crops: ['rice', 'jute'] },
    place: { lat: 25.75, lon: 89.25, alt: 12, acc: 4.5 },
    photo: 'door.jpg',
    member: [
        { name: 'Tuli', age: 3, illness: [{ what: 'fever' }, { what: 'cough\ncold' }] },
        { name: 'Babu', age: 70 },
    ],
});
const karim = opened('b', {
    name: 'Karim',
    district: '+8801700000000',
    visit: { date: '2026-12-21', age: 7, income: '.5', water: 'no', crops: ['fish'] },
});

const fill = (tables: Table[], records: Opened[], sheets: CsvFiles | Workbook) => {
    for (const r of records) rowsOf(tables[0]!, r, (table, cells) => sheets.row(table, cells));
    return sheets.end();
};
async function unpacked(blob: Blob): Promise<Record<string, string>> {
    const files = unzipSync(new Uint8Array(await blob.arrayBuffer()));
    return Object.fromEntries(
        Object.entries(files).map(([name, bytes]) => [
            name,
            new TextDecoder('utf-8', { ignoreBOM: true }).decode(bytes),
        ]),
    );
}
async function csv(look: Look, mark = false, records = [rina, karim], shape = household) {
    const tables = tablesOf(shape, look, 'household');
    const file = await fill(tables, records, new CsvFiles(tables, mark));
    if (tables.length > 1) return unpacked(file);
    return {
        'household.csv': new TextDecoder('utf-8', { ignoreBOM: true }).decode(await file.arrayBuffer()),
    };
}

describe('CSV of opened records', () => {
    it('has a file for the records and one for each repeat, as from the server', async () => {
        expect(await csv({})).toEqual({
            'household.csv': `_record,start,name,district,date,age,income,water,crops,place_latitude,place_longitude,place_altitude,place_accuracy,photo
a,2026-12-20T09:15:00.000+06:00,"রিনা, ""বড়""",'=cmd(),2026-12-20,41,10.50,yes,rice jute,25.75,89.25,12,4.5,door.jpg
b,,Karim,+8801700000000,2026-12-21,7,0.5,no,fish,,,,,
`,
            'household-member.csv': `_record,_row,_parent,_position,name,age
a,a/member[1],a,1,Tuli,3
a,a/member[2],a,2,Babu,70
`,
            'household-member-illness.csv': `_record,_row,_parent,_position,what
a,a/member[1]/illness[1],a/member[1],1,fever
a,a/member[1]/illness[2],a/member[1],2,"cough
cold"
`,
        });
    });

    // As the server's TestQuestionsThatBecameGroups.
    it('has a column for a question whose name is a group or repeat in other versions', async () => {
        const [a, b] = [opened('a', twoRead.a), opened('b', twoRead.b)];
        expect(await csv({}, false, [a, b], twoShapes)).toEqual({
            'household.csv':
                '_record,who,kids,place_latitude,place_longitude,place_altitude,place_accuracy,lat\n' +
                'a,Rina,,25.5,89.5,,,\nb,,none all,,,,,north\n',
            'household-who.csv': '_record,_row,_parent,_position,name\nb,b/who[1],b,1,Karim\n',
            'household-kids.csv':
                '_record,_row,_parent,_position,age\na,a/kids[1],a,1,3\na,a/kids[2],a,2,5\n',
            'household-tree.csv':
                '_record,_row,_parent,_position,size,tall\na,a/tree[1],a,1,7,\na,a/tree[2],a,2,9,\nb,b/tree[1],b,1,,7\n',
        });
        const { 'household.csv': words } = await csv(
            { headers: 'labels', fields: ['who#'] },
            false,
            [a],
            twoShapes,
        );
        expect(words).toBe('_record,Who\na,Rina\n');
    });

    it('can be in the words of the form, with groups and a column for each choice', async () => {
        const look: Look = {
            fields: ['name', 'visit'],
            headers: 'labels',
            values: 'labels',
            language: 'বাংলা (bn)',
            groups: true,
            split: true,
        };
        expect((await csv(look, true))['household.csv'])
            .toBe(`\uFEFF_record,নাম,পরিদর্শন/তারিখ,পরিদর্শন/বয়স,পরিদর্শন/আয়,পরিদর্শন/নিরাপদ পানি?,পরিদর্শন/ফসল,পরিদর্শন/ফসল/ধান,পরিদর্শন/ফসল/পাট,পরিদর্শন/ফসল/মাছ
a,"রিনা, ""বড়""",2026-12-20,41,10.50,হ্যাঁ,ধান; পাট,1,1,0
b,Karim,2026-12-21,7,0.5,না,মাছ,0,0,1
`);
    });

    it('has only the questions that were chosen, with the tables that lead to them', async () => {
        const files = await csv({ fields: ['member/illness/what'] });
        expect(Object.keys(files)).toEqual([
            'household.csv',
            'household-member.csv',
            'household-member-illness.csv',
        ]);
        expect(files['household.csv']).toBe('_record\na\nb\n');
        expect(files['household-member.csv']).toBe(
            '_record,_row,_parent,_position\na,a/member[1],a,1\na,a/member[2],a,2\n',
        );
        expect(await csv({ fields: ['name'] }, false, [])).toEqual({ 'household.csv': '_record,name\n' });
    });

    it('says of equal questions in two groups which is which', async () => {
        const ask = (above: string): Field[] =>
            ['a', 'b'].flatMap((g, i): Field[] => [
                { path: `${above}${g}`, kind: 'group', ...(i === 0 && { label: { en: 'Mother' } }) },
                { path: `${above}${g}/age`, kind: 'value', type: 'int', label: { en: 'Age' } },
                {
                    path: `${above}${g}/crops`,
                    kind: 'value',
                    type: 'select',
                    label: { en: 'Crops' },
                    choices: [
                        { value: 'rice', label: { en: 'Rice' } },
                        { value: ['jute', 'fish'][i]!, label: { en: 'Other' } },
                    ],
                },
                { path: `${above}${g}/only_${g}`, kind: 'value', label: { en: `Only ${g}` } },
            ]);
        const shape = householdWith(...ask(''), { path: 'kid', kind: 'repeat' }, ...ask('kid/'));
        const heads = async (look: Look) => {
            const files = await csv({ ...look, fields: ['a', 'b', 'kid'], split: true }, false, [], shape);
            return [files['household.csv'], files['household-kid.csv']];
        };
        // As in the server's TestSameQuestionsInTwoGroups.
        const names =
            'a/age,a/crops,a/crops/rice,a/crops/jute,only_a,b/age,b/crops,b/crops/rice,b/crops/fish,only_b\n';
        expect(await heads({})).toEqual([`_record,${names}`, `_record,_row,_parent,_position,${names}`]);
        const words =
            'Mother/Age,Mother/Crops,Mother/Crops/Rice,Mother/Crops/Other,Only a,b/Age,b/Crops,b/Crops/Rice,b/Crops/Other,Only b\n';
        expect(await heads({ headers: 'labels' })).toEqual([
            `_record,${words}`,
            `_record,_row,_parent,_position,${words}`,
        ]);
    });

    it('keeps out what a spreadsheet would run, and leaves what was measured', async () => {
        const shape = householdWith({ path: 'road', kind: 'value', type: 'geotrace' });
        const records = [
            opened('a', {
                name: "x;=1+cmd|' /C calc'!A0;y",
                district: 'a\t=1',
                visit: { income: '-5.0E0' },
                road: [
                    { lat: -23.1, lon: -46.1 },
                    { lat: -23.2, lon: '-46.2', alt: 1, acc: -1 },
                ],
            }),
            opened('b', { name: 'a\n-1+1\n-5', district: 'x;"@y', road: '-1;=2' }),
            opened('c', { road: [{ lat: '=1', lon: 2 }] }),
        ];
        const look: Look = { fields: ['name', 'district', 'visit/income', 'road'] };
        // As in the server's TestCSVKeepsFormulasOut.
        expect((await csv(look, false, records, shape))['household.csv']).toBe(
            `_record,name,district,income,road
a,x;'=1+cmd|' /C calc'!A0;y,a\t'=1,-5,-23.1 -46.1 0 0; -23.2 -46.2 1 -1
b,"a
'-1+1
-5","x;'""@y",,-1;'=2
c,,,,"[{""lat"":""=1"",""lon"":2}]"
`,
        );
    });

    it('names everything that a code can stand for', async () => {
        const records = [
            opened('a', { union: '1', seen: ['1', '2'] }),
            opened('b', { union: '1', seen: ['2'] }),
            opened('c', { union: '2' }),
        ];
        const look: Look = { fields: ['union', 'seen'], headers: 'labels', values: 'labels', split: true };
        const files = await csv(look, false, records, householdWith(...unions));
        expect(files['household.csv']).toBe(`_record,Union,Seen,Seen/1 (Alpha / Beta),Seen/Gamma
a,1 (Alpha / Beta),1 (Alpha / Beta); Gamma,1,1
b,1 (Alpha / Beta),Gamma,0,1
c,Gamma,,,
`);
    });

    it('can say when and by whom a record was made, in the time of this computer', async () => {
        const all = (await csv({ fields: ['visit/age'], system: true }, false, [karim]))['household.csv']!;
        const at = stamp(karim.row.received_at);
        expect(new Date(at).getTime()).toBe(karim.row.received_at);
        expect(at).toMatch(/^2026-12-2\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d)$/);
        expect(all).toBe(
            '_record,age,_name,_instance,_form_version,_revision,_collector,_source,_link,_review,_completed_at,_received_at,_updated_at,_files_missing\n' +
                `b,7,Visit uuid:b,uuid:b,1,1,Karim Ali,device,,received,${at},${at},${at},0\n`,
        );
    });
});

// The same values as in the server's TestGuard.
it.each([
    ['', ''],
    ['Rina', 'Rina'],
    ['=1+1', "'=1+1"],
    ['@x', "'@x"],
    ["'=y", "''=y"],
    ["'plain", "'plain"],
    ['\t=1', "'\t'=1"],
    ['\r\nx', "'\r\nx"],
    ['+8801700000000', '+8801700000000'],
    ['+880 17 00', '+880 17 00'],
    ['-3+1', "'-3+1"],
    ['a\n=1\n-2\n- b', "a\n'=1\n-2\n'- b"],
    ['x;-5;+880 17;@', "x;-5;+880 17;'@"],
    ['x;"=1+1;y', `x;'"=1+1;y`],
    ['a=b; c-d', 'a=b; c-d'],
    ['mail@example.org', 'mail@example.org'],
])('%j is written %j', (text, written) => expect(guard(text)).toBe(written));

describe('a spreadsheet of opened records', () => {
    it('keeps numbers, days and times as such, and everything else as text', async () => {
        const tables = tablesOf(household, {}, 'household');
        const files = await unpacked(await fill(tables, [rina, karim], new Workbook(tables, '…cut')));
        expect(Object.keys(files)).toEqual([
            'xl/worksheets/sheet1.xml',
            'xl/worksheets/sheet2.xml',
            'xl/worksheets/sheet3.xml',
            'xl/styles.xml',
            'xl/workbook.xml',
            'xl/_rels/workbook.xml.rels',
            '_rels/.rels',
            '[Content_Types].xml',
        ]);
        expect(files['xl/workbook.xml']).toContain(
            '<sheet name="household-member-illness" sheetId="3" r:id="rId3"/>',
        );
        const [head, first, second] = files['xl/worksheets/sheet1.xml']!.split('<row ').slice(1);
        expect(head).toContain(
            '<c r="A1" t="inlineStr" s="1"><is><t xml:space="preserve">_record</t></is></c>',
        );
        // The clock of the collector, not of this computer: 09:15.
        expect(first).toContain(`<c r="B2" s="3"><v>${momentSerial('2026-12-20T09:15')}</v></c>`);
        expect(first).toContain('রিনা, &quot;বড়&quot;');
        expect(first).toContain('>=cmd()</t>');
        expect(first).toContain(`<c r="E2" s="2"><v>${daySerial('2026-12-20')}</v></c>`);
        expect(first).toContain('<c r="G2"><v>10.50</v></c>');
        // A telephone number stays the text it is, and an empty answer has no cell.
        expect(second).toContain('<t xml:space="preserve">+8801700000000</t>');
        expect(second).not.toContain('r="B3"');
    });

    it('takes a number for one however it is written, and a code for text', async () => {
        const shape = householdWith(worked);
        const tables = tablesOf(shape, { fields: ['visit/income', 'worth'] }, 'household');
        const long = '9'.repeat(101);
        const texts =
            '1.0E7 +6000000.50 5.0E-4 .5 1.50 007 12E4 3.3333333333333335 8801700000000123 1.0E30 1e99'
                .split(' ')
                .concat(long);
        const cells: (string | undefined)[][] = [];
        for (const text of texts)
            rowsOf(tables[0]!, opened('a', { visit: { income: text }, worth: text }), (_, row) =>
                cells.push(row.slice(1).map((c) => c && `${c.kind[0]}:${c.text}`) as string[]),
            );
        // The server's TestNumbersInExports has the same.
        expect(cells).toEqual([
            ['n:10000000', 'n:10000000'],
            ['n:6000000.50', 't:+6000000.50'],
            ['n:0.0005', 'n:0.0005'],
            ['n:0.5', 'n:0.5'],
            ['n:1.50', 't:1.50'],
            ['n:007', 't:007'],
            ['n:120000', 't:12E4'],
            ['n:3.3333333333333335', 'n:3.3333333333333335'],
            ['n:8801700000000123', 't:8801700000000123'],
            ['n:1000000000000000000000000000000', 't:1.0E30'],
            ['t:1e99', 't:1e99'],
            [`t:${long}`, `t:${long}`],
        ]);
    });

    it('cuts a text that no cell can hold, and takes care of characters that XML does not know', async () => {
        const tables = tablesOf(household, { fields: ['name'] }, 'household');
        const strange = opened('x', { name: `\u0001_x0041_${'ক'.repeat(40_000)}` });
        const files = await unpacked(await fill(tables, [strange], new Workbook(tables, '…cut')));
        const text = /<t xml:space="preserve">(\uFFFD[^<]*)<\/t>/.exec(
            files['xl/worksheets/sheet1.xml']!,
        )![1]!;
        expect(text.startsWith('\uFFFD_x005F_x0041_ক')).toBe(true);
        expect(text.endsWith('ক…cut')).toBe(true);
        expect(text.replace('_x005F', '')).toHaveLength(32_767);
    });

    it('counts days as spreadsheets do', () => {
        expect(daySerial('1900-03-01')).toBe('61');
        expect(daySerial('2026-12-26')).toBe('46382');
        expect(momentSerial('2026-12-26T12:00:00.000+06:00')).toBe('46382.5');
        expect(Number(clockSerial('18:00'))).toBe(0.75);
        for (const no of ['1899-12-31', '2026-02-30', 'soon', '']) expect(daySerial(no)).toBeNull();
        expect(clockSerial('25:00')).toBeNull();
        expect([0, 25, 26, 701, 702].map(columnName)).toEqual(['A', 'Z', 'AA', 'ZZ', 'AAA']);
    });
});

it('packs files that are written at the same time one after the other', async () => {
    const zip = new ZipFile();
    const [a, b] = [zip.text('a.txt'), zip.text('b.txt')];
    b('second ');
    a('first ');
    b('file', true);
    a('file', true);
    zip.add('সই.png', new Uint8Array([1, 2, 3]));
    const files = await unpacked(await zip.end());
    expect(files).toEqual({ 'a.txt': 'first file', 'b.txt': 'second file', 'সই.png': '\x01\x02\x03' });
});
