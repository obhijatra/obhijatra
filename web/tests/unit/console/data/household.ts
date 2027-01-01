// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The form and the records of the server's own tests (server/internal/data/datatest and find_test.go),
// so that what the browser works out for opened records can be compared with what the server says.
import { Shape } from '@/console/areas/data/shape';
import type { Opened } from '@/console/areas/data/opened/find';
import type { Field, RecordOut } from '@/lib/api/types.gen';

const EN = 'English (en)';
const BN = 'বাংলা (bn)';
const words = (en: string, bn: string) => ({ [EN]: en, [BN]: bn });
const value = (path: string, type: string, en: string, bn: string, more: Partial<Field> = {}): Field => ({
    path,
    kind: 'value',
    type,
    label: words(en, bn),
    ...more,
});
const yesNo = [
    { value: 'yes', label: words('Yes', 'হ্যাঁ') },
    { value: 'no', label: words('No', 'না') },
];

export const household = new Shape({
    languages: [EN, BN],
    default_language: EN,
    versions: [{ id: 'v1', name: '1' }],
    plain: {},
    fields: [
        { path: 'start', kind: 'value', type: 'dateTime', meta: true },
        value('name', 'string', 'Name', 'নাম'),
        value('district', 'string', 'District', 'জেলা'),
        { path: 'visit', kind: 'group', label: words('Visit', 'পরিদর্শন') },
        value('visit/date', 'date', 'Date', 'তারিখ'),
        value('visit/age', 'int', 'Age', 'বয়স'),
        value('visit/income', 'decimal', 'Income', 'আয়'),
        value('visit/water', 'select1', 'Safe water?', 'নিরাপদ পানি?', { choices: yesNo }),
        value('visit/crops', 'select', 'Crops', 'ফসল', {
            choices: [
                { value: 'rice', label: words('Rice', 'ধান') },
                { value: 'jute', label: words('Jute', 'পাট') },
                { value: 'fish', label: words('Fish', 'মাছ') },
            ],
        }),
        value('place', 'geopoint', 'Place', 'স্থান'),
        value('photo', 'binary', 'Photo', 'ছবি', { media: 'image/*' }),
        { path: 'member', kind: 'repeat', label: words('Member', 'সদস্য') },
        value('member/name', 'string', "Member's name", 'সদস্যের নাম'),
        value('member/age', 'int', "Member's age", 'সদস্যের বয়স'),
        { path: 'member/illness', kind: 'repeat', label: words('Illness', 'অসুখ') },
        value('member/illness/what', 'string', 'What', 'কী'),
        { path: 'meta/instanceID', kind: 'value', type: 'string', meta: true },
        { path: 'meta/instanceName', kind: 'value', type: 'string', meta: true },
    ],
});

/** The household form with other questions besides. */
export const householdWith = (...fields: Field[]) =>
    new Shape({
        languages: [EN, BN],
        default_language: EN,
        versions: [...household.allVersions],
        plain: {},
        fields: [...household.fields, ...fields],
    });

export const worked: Field = { path: 'worth', kind: 'value', type: 'string', calculated: true };

/** Codes that begin anew in every district, as in the server's TestCodesWithSeveralMeanings. */
export const unions: Field[] = (['select1', 'select'] as const).map((type, i) => ({
    path: ['union', 'seen'][i]!,
    kind: 'value',
    type,
    label: { [EN]: ['Union', 'Seen'][i]! },
    choices: ['1 Alpha', '2 Gamma', '1 Beta', '2 Gamma'].map((c) => ({
        value: c[0]!,
        label: { [EN]: c.slice(2) },
    })),
}));

/**
 * A form in which who and place were questions in v2 and kids was a repeat, and the other way round in
 * v3, as in the server's TestFindQuestionsThatBecameGroups.
 */
export const twoShapes = new Shape({
    languages: [EN],
    default_language: EN,
    versions: [
        { id: 'v3', name: '3' },
        { id: 'v2', name: '2' },
    ],
    plain: { 'who#': ['v2'], 'kids#': ['v3'], 'place#': ['v2'], 'tree/size#': ['v2'] },
    fields: [
        { path: 'who#', kind: 'value', type: 'string', label: { [EN]: 'Who' } },
        { path: 'who', kind: 'repeat', label: { [EN]: 'All who' } },
        { path: 'who/name', kind: 'value', type: 'string' },
        { path: 'kids#', kind: 'value', type: 'select' },
        { path: 'kids', kind: 'repeat' },
        { path: 'kids/age', kind: 'value', type: 'int' },
        { path: 'place#', kind: 'value', type: 'geopoint' },
        { path: 'place', kind: 'group' },
        { path: 'place/lat', kind: 'value', type: 'string' },
        { path: 'tree', kind: 'repeat' },
        { path: 'tree/size#', kind: 'value', type: 'int' },
        { path: 'tree/size', kind: 'group' },
        { path: 'tree/size/tall', kind: 'value', type: 'int' },
    ],
});
export const TWO_SHAPES = {
    a: '<data><who>Rina</who><kids><age>3</age></kids><kids><age>5</age></kids><place>25.5 89.5</place><tree><size>7</size></tree><tree><size>9</size></tree></data>',
    b: '<data><who><name>Karim</name></who><kids>none all</kids><place><lat>north</lat></place><tree><size><tall>7</tall></size></tree></data>',
};
/** What is read from the two, the first from v2 and the second from v3. */
export const twoRead = {
    a: {
        'who#': 'Rina',
        kids: [{ age: 3 }, { age: 5 }],
        'place#': { lat: 25.5, lon: 89.5 },
        tree: [{ 'size#': 7 }, { 'size#': 9 }],
    },
    b: {
        who: [{ name: 'Karim' }],
        'kids#': ['none', 'all'],
        place: { lat: 'north' },
        tree: [{ size: { tall: 7 } }],
    },
};

const NOON = Date.UTC(2026, 11, 26, 10);
const HOUR = 3_600_000;

export const recordOf = (id: string, more: Partial<RecordOut> = {}): RecordOut => ({
    id,
    instance: `uuid:${id}`,
    title: `Visit uuid:${id}`,
    version: 'v1',
    account: 'karim',
    collector: 'Karim Ali',
    source: 'device',
    link_name: '',
    review: 'received',
    revision: 1,
    files: 0,
    files_missing: 0,
    conflict: false,
    sealed: false,
    device: 'phone',
    link: '',
    quarantine: '',
    completed_at: NOON,
    received_at: NOON,
    updated_at: NOON,
    deleted_at: 0,
    values: {},
    ...more,
});

export const opened = (id: string, data: Record<string, unknown>, more: Partial<RecordOut> = {}): Opened => ({
    row: recordOf(id, more),
    data,
    flagged: false,
});

/** Amounts the way devices write them, as in the server's TestFindNumbersHoweverTheyAreWritten. */
export const incomes = [
    '1.0E7',
    '12345678.5',
    '5',
    '+6000000.50',
    '5.0E-4',
    '',
    'not known',
    '.5',
    '-1.23456785E7',
    `1.${'3'.repeat(17_000)}`,
    '9'.repeat(140_000),
].map((income, i) => opened('abcdefghijk'[i]!, { visit: { income } }));

/** Four visits, one received each hour. */
export const visits: Opened[] = [
    {
        name: 'Rina',
        district: 'Rangpur',
        visit: { date: '2026-12-20', age: 41, income: '10.50', water: 'yes', crops: ['rice', 'jute'] },
        place: { lat: 25.75, lon: 89.25, alt: 0, acc: 4.5 },
        member: [
            { name: 'Tuli', age: 3 },
            { name: 'Babu', age: 70 },
        ],
    },
    {
        name: 'Karim',
        district: 'Dhaka',
        visit: { date: '2026-12-21', age: 7, income: '9.75', water: 'no', crops: ['fish'] },
        member: [{ age: 12 }],
    },
    {
        name: 'Mina',
        district: 'Rangpur',
        visit: { age: 41, water: 'yes' },
        place: { lat: '25.5', lon: '89.5' },
    },
    { name: 'ক'.repeat(700), district: 'Khulna' },
].map((data, i) => {
    const at = NOON - (3 - i) * HOUR;
    return opened('abcd'[i]!, data, { received_at: at, completed_at: at, updated_at: at });
});
