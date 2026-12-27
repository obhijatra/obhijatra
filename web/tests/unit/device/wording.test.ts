// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { beforeAll, describe, expect, it } from 'vitest';
import en from '../../../../strings/device.en.json';
import { DeviceError } from '@/device/errors';
import { deviceErrorText, reasonText, words } from '@/device/wording';

const contract = readFileSync(
    fileURLToPath(new URL('../../../../contracts/osp-v1.md', import.meta.url)),
    'utf8',
);

/** The codes in the first column of the table that follows these words. */
function reasons(before: string): string[] {
    const [, after = ''] = contract.split(before);
    const [table = ''] = after.trimStart().split('\n\n');
    return table.split('\n').flatMap((l) => (l.split('|')[1] ?? '').match(/(?<=`)[a-z_]+(?=`)/g) ?? []);
}

describe('the wording of this layer', () => {
    beforeAll(() => words.load());

    // That every code of this layer has words is checked when the code is compiled.
    it('has words for an error, and for something that is none', () => {
        expect(deviceErrorText(new DeviceError('locked'))).toBe(en.locked);
        expect(deviceErrorText(new TypeError('x is undefined'))).toBe(en.unexpected);
    });

    it('has words for every reason that the contract names', () => {
        const [put, refused] = [reasons('Reasons with `quarantined`:'), reasons('Reasons with `rejected`:')];
        expect([put.length > 9, refused.length > 7]).toEqual([true, true]);
        for (const reason of [...put, ...refused]) {
            expect(reasonText({ state: 'sent', reason }), reason).not.toBe(en.reason_unknown);
        }
    });

    it('says why a record waits, and something about a reason that only a later server knows', () => {
        expect(reasonText({ state: 'waiting', reason: '' })).toBe('');
        expect(reasonText({ state: 'waiting', reason: 'busy' })).toBe(en.busy);
        expect(reasonText({ state: 'waiting', reason: 'too_many_open' })).toBe(en.reason_too_many_open);
        expect(reasonText({ state: 'attention', reason: 'too_large' })).toBe(en.reason_too_large);
        expect(reasonText({ state: 'attention', reason: 'wrong_moon' })).toBe(en.reason_unknown);
    });
});
