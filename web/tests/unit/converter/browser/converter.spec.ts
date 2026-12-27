// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFile } from 'node:fs/promises';
import { expect, test, type Page } from '@playwright/test';
import type { LoadProgress, Workbook } from '../../../../src/converter/types';
import { repository } from '../node-runtime';

const site = process.env.CONVERTER_SITE!;
const golden = `${repository}converter/samples/golden/`;

/** Things that must never happen, whatever the test does. */
const wrong: string[] = [];

async function open(page: Page): Promise<void> {
    page.on('console', (message) => {
        if (message.type() === 'error') wrong.push(message.text());
    });
    page.on('pageerror', (error) => wrong.push(String(error)));
    page.on('request', (request) => {
        if (!request.url().startsWith(site) && !request.url().startsWith('data:')) wrong.push(request.url());
    });
    await page.goto(site);
    await page.waitForFunction(() => 'converterTools' in window);
}

/** The bytes of the converter's files that our server sent since the last question. */
async function sent(): Promise<Record<string, number>> {
    const all = (await (await fetch(`${site}sent`)).json()) as Record<string, number>;
    return Object.fromEntries(Object.entries(all).filter(([name]) => name.startsWith('tools/')));
}

function form(rows: Workbook['sheets'][number]['rows'], choices: string[][] = []): Workbook {
    const columns = (names: string[]) => names.map((header) => ({ header }));
    return {
        schema: 'obhijatra-workbook/1',
        sheets: [
            { name: 'survey', role: 'survey', columns: columns(['type', 'name', 'label']), rows },
            {
                name: 'choices',
                role: 'choices',
                columns: columns(['list_name', 'name', 'label']),
                rows: choices.map((cells) => ({ cells })),
            },
        ],
    };
}

const small = form([{ cells: ['text', 'a', 'One'] }]);

test.beforeEach(() => {
    wrong.length = 0;
});
test.afterEach(() => {
    expect(wrong).toEqual([]);
});

test('loads under our security rules, once', async ({ page, context }) => {
    const load = async (p: Page) => {
        await sent();
        await open(p);
        const times = await p.evaluate(async (workbook) => {
            const seen: LoadProgress[] = [];
            const start = performance.now();
            await window.converterTools.converter().load((progress) => seen.push(progress));
            const loaded = performance.now();
            const first = await window.converterTools.converter().convert(workbook);
            const converted = performance.now();
            await window.converterTools.converter().convert(workbook);
            return {
                ok: first.ok,
                load: Math.round(loaded - start),
                first: Math.round(converted - loaded),
                second: Math.round(performance.now() - converted),
                seen,
            };
        }, small);
        const files = await sent();
        const bytes = Object.values(files).reduce((sum, size) => sum + size, 0);
        console.log(
            `  load ${times.load} ms, first form ${times.first} ms, next ${times.second} ms, ${bytes} bytes`,
        );
        expect(times.ok).toBe(true);
        return { ...times, bytes, files };
    };

    const cold = await load(page);
    expect(
        Object.keys(cold.files)
            .map((name) => name.split('/').at(-1))
            .sort(),
    ).toEqual(['pyodide.asm.mjs', 'pyodide.asm.wasm.gz', 'pyodide.mjs', 'python.zip', 'python_stdlib.zip']);
    const downloads = cold.seen.filter((progress) => progress.phase === 'download');
    expect(downloads.at(-1)).toEqual({ phase: 'download', loaded: cold.bytes, total: cold.bytes });
    expect(downloads.map((d) => d.loaded)).toEqual(downloads.map((d) => d.loaded).sort((a, b) => a - b));
    expect(cold.seen.slice(-2).map((progress) => progress.phase)).toEqual(['start', 'ready']);
    expect(cold.bytes).toBeLessThan(9_000_000);

    const warm = await load(await context.newPage());
    expect(warm.bytes).toBe(0);
});

test('converts every good sample, and the form engine of ODK opens the result', async ({ page }) => {
    await open(page);
    const names = (await (await fetch(`${site}samples/good.txt`)).text()).split('\n');
    expect(names.length).toBeGreaterThanOrEqual(40);
    for (const name of names) {
        await test.step(name, async () => {
            const { result, form: opened } = await page.evaluate(async (sample) => {
                const result = await window.converterTools
                    .converter()
                    .convert(await window.converterTools.sample(sample));
                return { result, form: result.xform && (await window.converterTools.open(result.xform)) };
            }, name);
            expect(result.problems).toEqual([]);
            expect(result.xform?.length).toBe((await readFile(`${golden}${name}.xml`, 'utf8')).length);
            expect(opened).toMatchObject({ nodes: expect.arrayContaining([expect.any(String)]) });
        });
    }
});

function largeForm(questions: number, choices: number): Workbook {
    const rows = Array.from({ length: questions }, (_, i) => ({
        cells: [i % 2 ? 'integer' : 'select_one list', `q${i}`, i ? `After ${'${'}q${i - 1}}` : 'First'],
    }));
    return form(
        rows,
        Array.from({ length: choices }, (_, i) => ['list', `c${i}`, `Choice ${i}`]),
    );
}

test('converts a large form in reasonable time', async ({ page }) => {
    await open(page);
    const answer = await page.evaluate(
        async (workbook) => {
            const converter = window.converterTools.converter();
            await converter.load();
            const file = await converter.writeWorkbook(workbook);
            const start = performance.now();
            const result = await converter.convert(file);
            return { ok: result.ok, size: file.length, time: Math.round(performance.now() - start) };
        },
        largeForm(300, 5000),
    );
    console.log(`  300 questions and 5,000 choices, ${answer.size} bytes: ${answer.time} ms`);
    expect(answer.ok).toBe(true);
    expect(answer.time).toBeLessThan(60_000);
});

test('stops a form that takes too long and goes on with the next', async ({ page }) => {
    await open(page);
    // Seconds of work on any computer, while the small form takes a few hundredths of a second.
    const large = largeForm(2000, 20_000);
    const answers = await page.evaluate(
        async ([slow, quick]) => {
            const converter = window.converterTools.converter('hurried', { timeLimit: 1000 });
            await converter.load();
            return [await converter.convert(slow!), await converter.convert(quick!)];
        },
        [large, small],
    );
    expect(answers[0]!.problems.map((problem) => problem.code)).toEqual(['converter_too_slow']);
    expect(answers[1]!.ok).toBe(true);
});

test('survives groups inside groups inside groups', async ({ page }) => {
    await open(page);
    const nested = (depth: number) =>
        form([
            ...Array.from({ length: depth }, (_, i) => ({ cells: ['begin_group', `g${i}`, `Group ${i}`] })),
            { cells: ['text', 'a', 'One'] },
            ...Array.from({ length: depth }, () => ({ cells: ['end_group'] })),
        ]);
    const answers = await page.evaluate(
        async ([deep, most]) => {
            const converter = window.converterTools.converter();
            return [await converter.convert(deep!), await converter.convert(most!)];
        },
        [nested(3000), nested(50)],
    );
    expect(answers[0]!.problems.map((problem) => problem.code)).toEqual(['nested_too_deep']);
    expect(answers[1]!.ok).toBe(true);
});

test('gives up before it takes all the memory of a phone', async ({ page }) => {
    await open(page);
    const answers = await page.evaluate(async (quick) => {
        const converter = window.converterTools.converter('patient', { timeLimit: 170_000 });
        const label = 'ক'.repeat(3000);
        const rows = Array.from({ length: 60_000 }, (_, i) => ({ cells: ['list', `c${i}`, label + i] }));
        const huge = structuredClone(quick);
        huge.sheets[1]!.rows = rows;
        const first = await converter.convert(huge);
        return [first.problems.map((problem) => problem.code), (await converter.convert(quick)).ok];
    }, small);
    expect(answers).toEqual([['converter_out_of_memory'], true]);
});

test('says why it cannot be loaded, and loads when it can', async ({ page }) => {
    await open(page);
    const load = () =>
        page.evaluate(() =>
            window.converterTools
                .converter()
                .load()
                .then(
                    () => 'loaded',
                    (error: { code: string }) => error.code,
                ),
        );
    // Pyodide says nothing itself when the machine code does not come.
    for (const file of ['**/python.zip', '**/pyodide.asm.wasm.gz', '**/pyodide.asm.mjs']) {
        await page.route(file, (route) => route.abort());
        expect(await load(), file).toBe('network');
        await page.unroute(file);
    }
    // Stands in for a browser that cannot read the script.
    await page.route('**/pyodide.mjs', (route) =>
        route.fulfill({ contentType: 'text/javascript', body: 'let let' }),
    );
    expect(await load()).toBe('browser');
    await page.unroute('**/pyodide.mjs');
    // And one that cannot run the machine code.
    await page.route('**/pyodide.asm.wasm.gz', (route) =>
        route.fulfill({ contentType: 'application/wasm', body: 'not this' }),
    );
    expect(await load()).toBe('browser');
    await page.unroute('**/pyodide.asm.wasm.gz');
    wrong.length = 0;
    expect(await load()).toBe('loaded');
});
