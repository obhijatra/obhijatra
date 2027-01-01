// @vitest-environment happy-dom
// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import 'fake-indexeddb/auto';
import { describe, expect, it } from 'vitest';
import type { FormSummary } from '@/device';
import { byProject } from '@/collect/state/forms';
import { foundNote } from '@/collect/state/lists';
import { daysLeft } from '@/collect/state/notices';
import { platformOf } from '@/collect/state/platform';
import { t } from '@/collect/words';

const day = 86_400_000;

describe('the time that may pass without a connection', () => {
    it('is spoken of only near its end', () => {
        expect(daysLeft(day, 30, 2 * day)).toBe(null);
        expect(daysLeft(day, 30, 25 * day)).toBe(6);
        expect(daysLeft(day, 30, 30.5 * day)).toBe(1);
        expect(daysLeft(day, 30, 40 * day)).toBe(0);
    });

    it('gives a day of notice when it is short, and none without a limit', () => {
        expect(daysLeft(day, 2, 2 * day)).toBe(1);
        expect(daysLeft(day, 0, 900 * day)).toBe(null);
        // Never connected: the first page speaks of that.
        expect(daysLeft(0, 30, 900 * day)).toBe(null);
    });
});

describe('the kind of device', () => {
    const iPhone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) Version/18.5 Safari/604.1';
    const mac = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Version/18.5 Safari/605.1.15';
    const android = 'Mozilla/5.0 (Linux; Android 13; SM-A037F) Chrome/143.0.0.0 Mobile Safari/537.36';

    it('is known, also for an iPad that calls itself a Mac', () => {
        expect([platformOf(iPhone, 5), platformOf(mac, 5), platformOf(mac, 0)]).toEqual([
            'ios',
            'ios',
            'computer',
        ]);
        expect(platformOf(android, 5)).toBe('android');
    });
});

describe('the list of forms', () => {
    const form = (name: string, project: string, state = 'open') =>
        ({ id: name, item: { name, project, state } }) as FormSummary;

    it('stands under the projects, with what is ending last', () => {
        const forms = [form('Old survey', 'b', 'closing'), form('New survey', 'b'), form('Well', 'a')];
        const projects = [
            { id: 'b', name: 'Health' },
            { id: 'a', name: 'Water' },
        ];
        const seen = byProject(forms, projects).map((p) => [p.name, ...p.forms.map((f) => f.item.name)]);
        expect(seen).toEqual([
            ['Health', 'New survey', 'Old survey'],
            ['Water', 'Well'],
        ]);
    });
});

describe('the search in a shared list', () => {
    const note = (search: string, found: number, size = 900) =>
        foundNote({ search, most: 50, size, found: Array.from({ length: found }) });

    it('says how to find an entry that is not among those shown', async () => {
        await t.load();
        expect(note('', 51)).toBe('The first 50 of 900 entries. Type a few letters to find one.');
        expect(note('ra', 51)).toBe('The first 50 that fit. Type more letters to find one.');
        expect(note('rahi', 3)).toBe('3 entries');
        expect(note('xyz', 0)).toBe('Nothing found. Try fewer letters.');
    });

    it('does not ask for fewer letters while the list is empty', async () => {
        await t.load();
        expect(note('', 0, 0)).toBe('This list has no entries yet.');
    });
});
