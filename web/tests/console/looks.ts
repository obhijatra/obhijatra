// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';
import { expect, type Look, sideways, SIZES } from './site';

// What every page of the console goes through in several sizes, languages and colours: no barrier
// that axe can find, nothing to scroll sideways, and a picture for people to look at. The pictures
// are in test-results/pictures or the folder E2E_PICTURES names; letters are drawn a little
// differently on every system, so they are not compared by machine.
const folder =
    process.env.E2E_PICTURES ?? fileURLToPath(new URL('../../test-results/pictures', import.meta.url));
mkdirSync(folder, { recursive: true });

export const LOOKS: Look[] = [
    { size: 'desktop', scheme: 'light', language: 'en' },
    { size: 'desktop', scheme: 'dark-hc', language: 'bn' },
    { size: 'tablet', scheme: 'light-hc', language: 'en' },
    { size: 'tablet', scheme: 'light', language: 'bn' },
    { size: 'phone', scheme: 'dark', language: 'bn' },
    { size: 'phone', scheme: 'light', language: 'en', text: 200 },
];

/** The wording of a page, to find buttons by in either language. The areas named last win. */
export function words(language: string, ...areas: string[]): (key: string) => string {
    const all = Object.assign(
        {},
        ...areas.map((area) =>
            JSON.parse(
                readFileSync(new URL(`../../../strings/${area}.${language}.json`, import.meta.url), 'utf8'),
            ),
        ),
    ) as Record<string, string>;
    return (key) => all[key]!;
}

/** Looks for barriers and takes the picture. `without` names rules of axe that do not fit here. */
export async function inspect(page: Page, name: string, look: Look, without: string[] = []): Promise<void> {
    const { size = 'desktop', scheme, language = 'en', text = 100 } = look;
    const title = `${name}, ${size}, ${scheme}, ${language}, ${text} %`;
    expect.soft(await sideways(page), title).toBe(0);
    // What is still fading in has too little contrast for a moment.
    await page.evaluate(() =>
        Promise.allSettled(
            document
                .getAnimations()
                .filter((x) => x.effect?.getComputedTiming().endTime !== Infinity)
                .map((x) => x.finished),
        ).then(() => undefined),
    );
    const rules = Object.fromEntries(without.map((id) => [id, { enabled: false }]));
    const { violations } = await new AxeBuilder({ page: page as never })
        .options({ rules: { 'target-size': { enabled: true }, ...rules } })
        .analyze();
    const found = violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join('\n')}`);
    expect.soft(found, title).toEqual([]);

    // As tall as the page, within reason, so that what stays in sight stands at its end.
    if (!(await page.locator('dialog[open]').count())) {
        const height = await page.evaluate(() => document.documentElement.scrollHeight);
        await page.setViewportSize({
            width: SIZES[size].width,
            height: Math.min(Math.max(height, SIZES[size].height), 3200),
        });
    }
    await page.screenshot({
        path: `${folder}/${name}-${size}-${language}-${scheme}${text > 100 ? `-${text}` : ''}.png`,
    });
}
