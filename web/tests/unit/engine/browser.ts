// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * The form engine needs a browser's own XML documents, which the imitations for Node do not have. Its tests
 * therefore run in a real browser, by default Chromium; set ENGINE_BROWSER to `firefox` or `webkit` for another.
 * On GitHub, tests/fill/stories.spec.ts tells the stories in all three.
 */

import { chromium, firefox, webkit, type Browser, type Page } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';

const ADDRESS = 'https://engine.test/';
/** As the server sends it (server/internal/webui): the engine may not run text as a script. */
const POLICY = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'";
const web = fileURLToPath(new URL('../../../', import.meta.url));

async function bundle(): Promise<string> {
    const built = await build({
        configFile: false,
        root: web,
        logLevel: 'error',
        resolve: { alias: { '@': `${web}src` } },
        define: {
            __VUE_OPTIONS_API__: 'false',
            __VUE_PROD_DEVTOOLS__: 'false',
            __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: 'false',
        },
        build: {
            write: false,
            minify: false,
            target: 'chrome107',
            rolldownOptions: { input: `${web}tests/unit/engine/browser-entry.ts` },
        },
    });
    const [output] = Array.isArray(built) ? built : [built];
    if (!output || !('output' in output)) throw new Error('nothing was built');
    const chunks = output.output.filter((o) => o.type === 'chunk');
    if (chunks.length !== 1 || !chunks[0]) throw new Error(`expected one script, got ${chunks.length}`);
    return chunks[0].code;
}

export interface EngineBrowser {
    /** In the time zone Asia/Dhaka. */
    readonly page: Page;
    readonly pageIn: (zone: string) => Promise<Page>;
    readonly close: () => Promise<void>;
}

const kinds = { chromium, firefox, webkit };

export async function openBrowser(
    name = (process.env.ENGINE_BROWSER ?? 'chromium') as keyof typeof kinds,
): Promise<EngineBrowser> {
    const [script, browser]: [string, Browser] = await Promise.all([bundle(), kinds[name].launch()]);
    const open = async (timezoneId: string): Promise<Page> => {
        const page = await browser.newPage({ timezoneId, locale: 'en-GB' });
        await page.route(`${ADDRESS}**`, (route) =>
            route.request().url().endsWith('.js')
                ? route.fulfill({ contentType: 'text/javascript', body: script })
                : route.fulfill({
                      contentType: 'text/html',
                      headers: { 'Content-Security-Policy': POLICY },
                      body: '<!doctype html><script type="module" src="/engine.js"></script>',
                  }),
        );
        await page.exposeFunction('setClock', (now: string) => page.clock.setFixedTime(new Date(now)));
        const failed = new Promise<never>((_, reject) => page.once('pageerror', reject));
        await page.goto(ADDRESS);
        await Promise.race([page.waitForFunction(() => 'tools' in globalThis), failed]);
        return page;
    };
    const pages = new Map<string, Promise<Page>>();
    const pageIn = (zone: string) => {
        const page = pages.get(zone) ?? open(zone);
        pages.set(zone, page);
        return page;
    };
    return { page: await pageIn('Asia/Dhaka'), pageIn, close: () => browser.close() };
}
