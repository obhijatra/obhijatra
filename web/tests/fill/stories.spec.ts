// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test as base } from '@playwright/test';
import { openBrowser, type EngineBrowser } from '../unit/engine/browser';
import { refusal, stories, tell } from '../unit/engine/stories';

// The form engine tells the stories of conformance/ in all three kinds of browser, because XPath, dates and
// number formats are the browser's own. While working, use tests/unit/engine/conformance.test.ts: it is quicker.

const test = base.extend<object, { engine: EngineBrowser }>({
    engine: [
        async ({ browserName }, use) => {
            const engine = await openBrowser(browserName);
            await use(engine);
            await engine.close();
        },
        { scope: 'worker', timeout: 120_000 },
    ],
});

for (const { file, content, cases, refused } of stories) {
    test.describe(file, () => {
        if (refused) {
            test(`refuses ${content.form}: ${refused.code}`, async ({ engine }) => {
                const reason = await refusal(engine, content);
                expect(reason?.code).toBe(refused.code);
                expect(reason?.message).toContain(refused.mentions ?? '');
            });
        }
        for (const story of cases) {
            test(`${story.name}`, async ({ engine }) => {
                expect(await tell(engine, content, story)).toBeNull();
            });
        }
    });
}
