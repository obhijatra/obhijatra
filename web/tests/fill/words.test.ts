// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { beforeAll, describe, expect, it } from 'vitest';
import type { Appearance } from '@/engine/types';
import { dateInWords } from '@/fill/calendars';
import { withFault } from '@/fill/context';
import { workedOut } from '@/fill/tree';
import { t } from '@/fill/wording';
import { switchLocale } from '@/lib/i18n/locale';

/** Answers and problems as people read them. */

const asked = (more: Partial<Appearance> = {}) =>
    ({ date: null, calendar: null, others: [], ...more }) as unknown as Appearance;

beforeAll(() => t.load());

describe('dates', () => {
    it('are said as far as the question asked for them', () => {
        expect(dateInWords('2024-02-29', asked())).toBe('29 February 2024');
        expect(dateInWords('2024-02-01', asked({ date: 'month-year' }))).toBe('February 2024');
        expect(dateInWords('2024-01-01', asked({ date: 'year' }))).toBe('2024');
    });

    it('are said in the calendar of the question first, with the ordinary date beside it', () => {
        expect(dateInWords('2026-04-14', asked({ others: ['bangla'] }))).toBe(
            '1 Boishakh 1433 (14 April 2026)',
        );
        expect(dateInWords('2024-02-29', asked({ calendar: 'coptic' }))).toBe(
            '21 Amshir 1740 (29 February 2024)',
        );
        expect(dateInWords('2026-04-14', asked({ others: ['bangla'], date: 'month-year' }))).toBe(
            'Boishakh 1433 (14 April 2026)',
        );
    });

    it('use the digits of the reader', async () => {
        switchLocale('bn');
        await t.load();
        expect(dateInWords('2026-04-14', asked({ others: ['bangla'] }))).toBe('১ বৈশাখ ১৪৩৩ (১৪ এপ্রিল ২০২৬)');
        expect(dateInWords('2024-01-01', asked({ date: 'year' }))).toBe('২০২৪');
        expect(workedOut('13')).toBe('১৩');
        switchLocale('en');
    });
});

it('puts a problem behind its question with one mark between them', () => {
    expect(withFault('House number', 'Answer this.')).toBe('House number: Answer this.');
    expect(withFault('What colour is it?', 'Answer this.')).toBe('What colour is it? Answer this.');
    expect(withFault('নাম লিখুন।', 'উত্তর দিন।')).toBe('নাম লিখুন। উত্তর দিন।');
});
