// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** The stories of conformance/ that hold on the web. Vitest and Playwright both run them. */

import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { composed } from '@/lib/search';
import type { EngineBrowser } from './browser';
import type { Case, CaseFile } from './format';
import type { CaseInput } from './harness';

const folder = fileURLToPath(new URL('../../../../conformance/', import.meta.url));
const text = (path: string) => readFileSync(folder + path, 'utf8');
/** A form or a list as an app gets it from the server (contracts/xform-profile.md, section 3). */
const kept = (path: string) => composed(text(path));
/** Cases that name no time all run at this one. */
const NOW = '2026-12-26T10:00:00+06:00';
const ZONE = 'Asia/Dhaka';
const isHere = (only?: readonly string[]) => !only || only.includes('web');

export const stories = readdirSync(`${folder}cases`)
    .filter((file) => file.endsWith('.json'))
    .sort()
    .map((file) => {
        const content = JSON.parse(text(`cases/${file}`)) as CaseFile;
        const { refused } = content;
        return {
            file,
            content,
            cases: content.cases.filter((c) => isHere(c.only)),
            refused: refused && isHere(refused.only) ? refused : undefined,
        };
    });

const listsIn = (files: Readonly<Record<string, string>> = {}) =>
    Object.fromEntries(Object.entries(files).map(([name, path]) => [name, kept(`lists/${path}`)]));

const input = (content: CaseFile, test: Case): CaseInput => ({
    xform: kept(`forms/${content.form}`),
    files: listsIn(content.files),
    test: { ...test, steps: test.steps.map((s) => (s.lists ? { ...s, lists: listsIn(s.lists) } : s)) },
});

/** What went otherwise than the story says, or null. */
export async function tell(browser: EngineBrowser, content: CaseFile, story: Case): Promise<string | null> {
    const page = await browser.pageIn(story.start?.zone ?? ZONE);
    await page.clock.setFixedTime(new Date(story.start?.now ?? NOW));
    return page.evaluate((i) => globalThis.tools.runCase(i), input(content, story));
}

/** Why the engine refuses the form. */
export function refusal(browser: EngineBrowser, content: CaseFile) {
    return browser.page.evaluate((i) => globalThis.tools.refusal(i), input(content, { name: '', steps: [] }));
}
