// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readdirSync } from 'node:fs';
import { expect } from '@playwright/test';
import { fillIn, type Hand, open, Person, plain, test } from './driver';

/**
 * Fills in every sample form through the screens, by mouse, touch and keyboard, in English and in Bangla, and
 * compares the finished record with one made by the engine alone from the same answers.
 */
/** The engine refuses this one, because a browser cannot do what it asks for; screens.spec.ts opens it. */
const REFUSED = ['golden/more_functions'];

const root = new URL('../../../', import.meta.url);
const names = ['conformance/forms/', 'converter/samples/golden/'].flatMap((folder) =>
    readdirSync(new URL(folder, root))
        .filter((f) => f.endsWith('.xml'))
        .map((f) => `${folder.split('/').at(-2)}/${f.slice(0, -4)}`)
        .filter((f) => !REFUSED.includes(f)),
);
const hands: readonly Hand[] = ['mouse', 'touch', 'keyboard'];

for (const [i, form] of ['everything', ...names].entries()) {
    // Each form by one hand, and the form with every question type by all three.
    for (const hand of form === 'everything' ? hands : [hands[i % 3]!]) {
        const language = i % 2 === 0 ? 'en' : 'bn';
        test(`${form}, by ${hand} in ${language}`, async ({ browser }) => {
            if (form === 'everything') test.setTimeout(240_000);
            const page = await open(browser, { form }, { phone: hand === 'touch', language });
            const { stuck } = await fillIn(page, new Person(page, hand, language));
            expect(stuck, 'questions without a good answer').toEqual([]);
            const [ours, planned] = await page.evaluate(async () => [
                window.fillTest.finished!.xml,
                await window.fillTest.planned(),
            ]);
            expect(plain(ours!)).toBe(plain(planned!));
        });
    }
}
