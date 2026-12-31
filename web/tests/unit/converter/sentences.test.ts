// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { describe as describeMessage } from '@/converter';
import bn from '../../../../strings/converter.bn.json';
import en from '../../../../strings/converter.en.json';

describe('what to show for a message', () => {
    it('has a sentence for the place, the problem, a suggestion and what to do', () => {
        const args = { name: 'agee', suggestion: 'age' };
        const at = { sheet: 'survey', row: 1204, column: 'relevant', cell: 'F1204' };
        expect(describeMessage({ severity: 'error', code: 'reference_unknown', args, at })).toEqual({
            place: { key: 'place_cell', args: { sheet: 'survey', cell: 'F1204' } },
            what: { key: 'problem_reference_unknown', args },
            suggestion: { key: 'did_you_mean', args },
            fix: { key: 'problem_reference_unknown_fix', args },
        });
    });

    it('names a row or a sheet when there is no cell', () => {
        const place = (at: { sheet: string; row?: number }) =>
            describeMessage({ kind: 'added', code: 'version', args: { value: '2026122601' }, at }).place;
        expect(place({ sheet: 'survey', row: 1204 })).toEqual({
            key: 'place_row',
            args: { sheet: 'survey', row: '1204' },
        });
        expect(place({ sheet: 'survey' })).toEqual({ key: 'place_sheet', args: { sheet: 'survey' } });
        expect(describeMessage({ kind: 'added', code: 'version', args: {} })).toEqual({
            what: { key: 'change_version', args: {} },
        });
    });

    it('has the same keys in both languages, spelled as Android needs them', () => {
        expect(Object.keys(bn)).toEqual(Object.keys(en));
        for (const key of Object.keys(en)) expect(key).toMatch(/^[a-z][a-z0-9_]*$/);
    });
});
