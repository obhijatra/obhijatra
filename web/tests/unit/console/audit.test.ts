// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { beforeAll, describe, expect, it } from 'vitest';
import { ACTIONS } from '@/console/areas/audit/actions';
import { detailsOf } from '@/console/areas/audit/details';
import { p } from '@/console/areas/people/words';
import type { RoleOut } from '@/lib/api/types.gen';
import { common, formatDate, setLocale } from '@/lib/i18n';
import wording from '../../../../strings/people.en.json';

describe('the filter of the audit log', () => {
    // The server's tests hold every action to a text in strings/people.en.json.
    it('offers every action the server records', () => {
        const offered = ACTIONS.flatMap(([kind, actions]) => actions.map((a) => `act_${kind}_${a}`));
        const recorded = Object.keys(wording).filter((key) => key.startsWith('act_'));
        expect(offered.toSorted()).toEqual(recorded.toSorted());
    });

    it('has a name for every kind of thing', () => {
        for (const [kind] of ACTIONS) expect(wording).toHaveProperty(`acts_${kind}`);
    });
});

describe('what was noted down with an entry', () => {
    const role = { id: 'collector', name: 'Collector', builtin: true } as RoleOut;
    const own = { id: 'r1', name: 'Bridge checker', builtin: false } as RoleOut;
    const read = (details: unknown) => detailsOf({ details }, [role, own]);

    beforeAll(async () => {
        await setLocale('en');
        await Promise.all([p.load(), common.load()]);
    });

    it('says in words which role was given, for which records and until when', () => {
        const until = new Date(2027, 2, 1).getTime();
        expect(read({ role: 'collector', rows: { kind: 'own' }, expires_at: until })).toEqual({
            lines: [
                ['Role', 'Collector'],
                ['Which records?', 'Only records they collected themselves'],
                ['Last day', formatDate(until - 1)],
            ],
            technical: [],
        });
        const some = { kind: 'match', field: 'district', property: 'district' };
        expect(read({ role: 'r1', rows: some }).lines).toEqual([
            ['Role', 'Bridge checker'],
            ['Which records?', 'Only records with a certain answer: district'],
        ]);
    });

    it('leaves out what says nothing, and keeps a number or a "no" that says something', () => {
        expect(read({ role: 'collector', expires_at: 0, note: '', keys: [], was: null })).toEqual({
            lines: [['Role', 'Collector']],
            technical: [],
        });
        expect(read({ auto_send: false, keep_sent_days: 0 }).technical).toEqual([
            ['auto_send', 'false'],
            ['keep_sent_days', '0'],
        ]);
        expect(read(null)).toEqual({ lines: [], technical: [] });
    });

    it('shows as it is what there are no words for', () => {
        expect(read({ role: 'gone', state: 'approved', rows: 3, changed: ['label'] })).toEqual({
            lines: [['State', 'Approved']],
            technical: [
                ['role', 'gone'],
                ['rows', '3'],
                ['changed', '["label"]'],
            ],
        });
    });

    it('is Bangla for who reads Bangla', async () => {
        await setLocale('bn');
        expect(read({ version: '2026122601' }).lines).toEqual([['সংস্করণ', '২০২৬১২২৬০১']]);
        await setLocale('en');
    });
});
