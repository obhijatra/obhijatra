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
