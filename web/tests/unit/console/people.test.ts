// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { beforeAll, expect, test } from 'vitest';
import { checkLines, fromLines, toLines } from '@/console/areas/people/draft';
import { checkGift, detailFor, giftOut, newGift, untilText } from '@/console/areas/people/roles';
import { p } from '@/console/areas/people/words';
import { browserName } from '@/console/devices';
import { t } from '@/console/words';
import type { RoleOut } from '@/lib/api/types.gen';
import { setLocale } from '@/lib/i18n';

beforeAll(async () => {
    await setLocale('en');
    await Promise.all([p.load(), t.load()]);
});

const role = (id: string, ...can: RoleOut['can']): RoleOut => ({
    id,
    name: id,
    description: '',
    scope: 'project',
    can,
    builtin: true,
    revision: '1',
});
const supervisor = role('supervisor', 'submission.read');
const designer = role('form-designer', 'form.read');

test('a limit by an answer names the question and the detail it is compared with', () => {
    const gift = {
        ...newGift('supervisor'),
        rows: 'match' as const,
        field: ' home/district ',
        value: 'bogura',
    };
    expect(checkGift(gift, supervisor)).toEqual({});
    expect(detailFor(gift.field)).toBe('district');
    expect(giftOut(gift, supervisor)).toEqual({
        role: 'supervisor',
        rows: { kind: 'match', field: 'home/district', property: 'district' },
    });
});

test('what is missing in a limit is said, and a role that shows no records has none', () => {
    const gift = { ...newGift('supervisor'), rows: 'match' as const };
    const wrong = checkGift(gift, supervisor);
    expect(wrong['field']).toBeTruthy();
    expect(wrong['value']).toBeTruthy();
    expect(checkGift(gift, designer)).toEqual({});
    expect(giftOut(gift, designer).rows).toEqual({ kind: 'all' });
    expect(checkGift(newGift(), undefined)['role']).toBeTruthy();
});

test('a role ends when its last day is over, and that day is the one people read', () => {
    const out = giftOut({ ...newGift('supervisor'), until: '2026-12-31' }, supervisor);
    expect(out.expires_at).toBe(new Date(2027, 0, 1).getTime());
    const given = { ...out, id: 'g', project: 'p', expires_at: out.expires_at! };
    expect(untilText(given)).toBe('Until 31 December 2026');
});

test('details of a person keep their order, and empty lines are left out', () => {
    const lines = [
        ...toLines({ district: 'bogura' }),
        { name: '', value: ' ' },
        { name: ' team', value: '7 ' },
    ];
    expect(checkLines(lines)).toBeUndefined();
    expect(fromLines(lines)).toEqual({ district: 'bogura', team: '7' });
    expect(checkLines([{ name: '', value: '7' }])).toBeTruthy();
    expect(checkLines([...lines, { name: 'team', value: '8' }])).toContain('team');
});

test('browsers are named by their maker and their system', () => {
    const names = [
        'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/143.0.0.0 Safari/537.36 Edg/143.0',
        'Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 Chrome/143.0.0.0 Mobile Safari/537.36',
        'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 Version/18.1 Mobile Safari/604.1',
        'Mozilla/5.0 (X11; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0',
    ].map(browserName);
    expect(names).toEqual(['Edge on Windows', 'Chrome on Android', 'Safari on iOS', 'Firefox on Linux']);
    expect(browserName('something else')).not.toBe('');
});

test('details and limits are kept in one spelling, so that a name typed twice is noticed', () => {
    const [one, two] = ['এলাকা\u09df', 'এলাকা\u09af\u09bc'];
    const lines = [
        { name: two, value: two },
        { name: one, value: '' },
    ];
    expect(checkLines(lines)).toBe(p('detail_twice', { name: one }));
    expect(fromLines(lines.slice(0, 1))).toEqual({ [one]: one });
    expect(detailFor(`home/${two}`)).toBe(one);
});
