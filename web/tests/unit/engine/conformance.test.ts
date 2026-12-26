// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { openBrowser, type EngineBrowser } from './browser';
import { refusal, stories, tell } from './stories';

// Firefox and Safari's engine tell the same stories in tests/fill/stories.spec.ts.

let browser: EngineBrowser;
beforeAll(async () => {
    browser = await openBrowser();
}, 120_000);
afterAll(() => browser?.close());

describe.each(stories)('$file', ({ content, cases, refused }) => {
    if (refused) {
        it(`refuses ${content.form}: ${refused.code}`, async () => {
            const reason = await refusal(browser, content);
            expect(reason?.code).toBe(refused.code);
            expect(reason?.message).toContain(refused.mentions ?? '');
        });
    }

    it.each(cases)('$name', async (story) => {
        expect(await tell(browser, content, story)).toBeNull();
    });
});

it('has at least 120 cases', () => {
    const count = stories.reduce((n, s) => n + s.content.cases.length + (s.content.refused ? 1 : 0), 0);
    expect(count).toBeGreaterThanOrEqual(120);
});
