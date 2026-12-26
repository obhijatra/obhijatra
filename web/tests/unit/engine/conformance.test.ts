// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { openBrowser, type EngineBrowser } from './browser';
import type { CaseFile } from './format';
import type { CaseInput } from './harness';

const folder = fileURLToPath(new URL('../../../../conformance/', import.meta.url));
const text = (path: string) => readFileSync(folder + path, 'utf8');
/** Cases that name no time all run at this one. */
const NOW = '2026-12-26T10:00:00+06:00';
const ZONE = 'Asia/Dhaka';

const files = readdirSync(`${folder}cases`)
    .filter((name) => name.endsWith('.json'))
    .sort()
    .map((name) => ({ name, content: JSON.parse(text(`cases/${name}`)) as CaseFile }));

let browser: EngineBrowser;
beforeAll(async () => {
    browser = await openBrowser();
}, 120_000);
afterAll(() => browser?.close());

describe.each(files)('$name', ({ content }) => {
    const input = (test: CaseFile['cases'][number]): CaseInput => ({
        xform: text(`forms/${content.form}`),
        files: Object.fromEntries(
            Object.entries(content.files ?? {}).map(([n, path]) => [n, text(`lists/${path}`)]),
        ),
        test,
    });

    const isHere = (only?: readonly string[]) => !only || only.includes('web');
    if (content.refused && isHere(content.refused.only)) {
        const { code, mentions = '' } = content.refused;
        it(`refuses ${content.form}: ${code}`, async () => {
            const given = input({ name: '', steps: [] });
            const reason = await browser.page.evaluate((i) => globalThis.tools.refusal(i), given);
            expect(reason?.code).toBe(code);
            expect(reason?.message).toContain(mentions);
        });
    }

    const own = content.cases.filter((c) => isHere(c.only));
    it.each(own)('$name', async (test) => {
        const page = await browser.pageIn(test.start?.zone ?? ZONE);
        await page.clock.setFixedTime(new Date(test.start?.now ?? NOW));
        expect(await page.evaluate((i) => globalThis.tools.runCase(i), input(test))).toBeNull();
    });
});

it('has at least 120 cases', () => {
    const count = files.reduce((sum, f) => sum + f.content.cases.length + (f.content.refused ? 1 : 0), 0);
    expect(count).toBeGreaterThanOrEqual(120);
});
