// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeAll, expect, it } from 'vitest';
import { b, builderWords, c, q } from '@/console/areas/builder/words';
import { setLocale, startStrings } from '@/lib/i18n';

beforeAll(() => startStrings([builderWords as never]));
afterEach(() => setLocale('en'));

it('Sentences with a number are right for none, one and several', () => {
    const missing = (n: number) => c('belongs_missing', { n, question: 'Which district?' });
    expect(missing(1)).toContain(
        '1 choice does not say yet to which answer of “Which district?” it belongs, so nobody will see it.',
    );
    expect(missing(3)).toContain(
        '3 choices do not say yet to which answer of “Which district?” they belong, so nobody will see them.',
    );
    expect([0, 1, 3].map((n) => c('found', { n, total: 20 }))).toEqual([
        'No choice found',
        '1 of 20 choices found',
        '3 of 20 choices found',
    ]);
    expect(b('cut_done', { n: 3 })).toBe('Go to the new place and paste the 3 there');
});

it('Wording that names no language does not break the sentences about a language', async () => {
    const said = () => {
        const [none, unnamed] = [c('language_none'), q('language_none')];
        return [
            c('language_removed', { language: none }),
            c('language_more', { language: none }),
            c('text_in', { text: 'Rice', language: none }),
            q('wording_other', { text: 'Rice', language: unnamed }),
            q('media_only', { language: unnamed }),
            q('media_not_in', { language: unnamed }),
            q('media_own', { language: unnamed }),
        ];
    };
    expect(said()).toEqual([
        'Removed with all its wording: Wording without a language',
        'More: Wording without a language',
        'Rice: Wording without a language',
        'No language named: Rice',
        'Only in one language: No language named',
        'No file yet: No language named',
        'Another file for one language only: No language named',
    ]);
    await setLocale('bn');
    expect(said()).toEqual([
        'সব লেখাসহ সরানো হয়েছে: ভাষার নাম ছাড়া লেখা',
        'ভাষার নাম ছাড়া লেখা: আরও',
        'Rice: ভাষার নাম ছাড়া লেখা',
        'ভাষার নাম নেই: Rice',
        'শুধু এক ভাষায়: ভাষার নাম নেই',
        'এখনো ফাইল নেই: ভাষার নাম নেই',
        'শুধু একটি ভাষার জন্য অন্য ফাইল: ভাষার নাম নেই',
    ]);
});
