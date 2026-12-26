// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { RecordState } from '@/ui/states';
import type { KeysetPage } from '@/ui/use/keyset';

// Invented households. No name, place or number here belongs to anyone.

export interface Row {
    id: string;
    head: string;
    union: string;
    members: number | null;
    by: string;
    at: number;
    minutes: number;
    review: RecordState;
    note: string;
}

const HEADS = [
    'আমেনা বেগম',
    'সুমন রায়',
    'শফিকুল ইসলাম',
    'তাসলিমা বেগম',
    'আব্দুল করিম',
    'রহিমা খাতুন',
    'Joynal Abedin',
    'মর্জিনা বেগম',
    'কৃষ্ণা রানী',
    'Shahida Parvin',
];
const UNIONS = ['Boali', 'Kholahati', 'Lakshmipur', 'Badiakhali'];
const PEOPLE = ['Jahid Hasan', 'Nasrin Akter', 'Rina Akter', 'Habibur Rahman'];
const STATES: RecordState[] = [
    'received',
    'received',
    'has_issues',
    'approved',
    'approved',
    'approved',
    'approved',
    'rejected',
    'approved',
];
const NOTES = ['', '', 'Members says 7, but the roster lists only 6 names.', ''];
const NEWEST = new Date(2026, 11, 16, 12, 5).getTime();

export const TOTAL = 1240;

export const record = (i: number): Row => ({
    id: `HH-${String(TOTAL - i).padStart(4, '0')}`,
    head: HEADS[i % HEADS.length]!,
    union: UNIONS[(i * 7) % UNIONS.length]!,
    members: i % 11 === 5 ? null : 2 + ((i * 5) % 9),
    by: PEOPLE[(i >> 1) % PEOPLE.length]!,
    at: NEWEST - i * 23 * 60_000,
    minutes: 14 + ((i * 13) % 31),
    review: STATES[i % STATES.length]!,
    note: NOTES[i % NOTES.length]!,
});

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

export async function fetchRows(after: string | null): Promise<KeysetPage<Row>> {
    await wait(after ? 400 : 0);
    const from = Number(after ?? 0);
    const rows = Array.from({ length: Math.min(25, TOTAL - from) }, (_, i) => record(from + i));
    return { rows, total: TOTAL, next: from + 25 < TOTAL ? String(from + 25) : null };
}

/** 10,000 villages, for the long list. */
export const villages = Array.from({ length: 10_000 }, (_, i) => ({
    value: i,
    label: `${['উত্তর বোয়ালী', 'Purba Kholahati', 'দক্ষিণ লক্ষ্মীপুর', 'Char Badiakhali', 'মধ্যপাড়া'][i % 5]} ${i + 1}`,
}));
