// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { ACTIONS } from '@/console/areas/audit/actions';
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
