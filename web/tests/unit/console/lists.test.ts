// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { beforeAll, describe, expect, it } from 'vitest';
import { columnsOf, guessUses } from '@/console/areas/lists/file';
import { whyHeld } from '@/console/areas/lists/list';
import { l } from '@/console/areas/lists/words';
import type { ListOut } from '@/lib/api/types.gen';
import { setLocale } from '@/lib/i18n';
import wording from '../../../../strings/lists.en.json';

beforeAll(async () => {
    await setLocale('en');
    await l.load();
});

describe('a change that waits', () => {
    // entity_changes in server/internal/store/migrations/0004_lists.sql has the same reasons. Those that are
    // about the record itself are decided where the record is.
    it('says why, for every reason that the server has', () => {
        for (const reason of [
            'create',
            'earlier',
            'approval',
            'deleted',
            'exists',
            'large',
            'outside',
        ] as const) {
            expect(whyHeld(reason)).toBe(wording[`held_${reason}`]);
        }
    });
});

describe('a file for a list', () => {
    it('has the columns of the list, whichever way their names were typed', async () => {
        const [one, two] = ['হ\u09df', 'হ\u09af\u09bc'];
        const columns = await columnsOf(new File([`label,${one}\nPump,1\n`], 'pumps.csv'));
        expect(guessUses(columns, { properties: [two] } as ListOut)).toEqual({ 0: 'label', 1: two });
    });
});
