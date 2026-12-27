// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Fails when a page of the built website is larger than size-budgets.json allows. After "npm run build":
//   node scripts/size.ts [file to append a Markdown summary to]

import { appendFileSync, existsSync, readFileSync, readdirSync } from 'node:fs';
import { join, posix } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { ShippedPart } from './shipped.ts';
import { sentSize } from './vite-packed.ts';

export type Budgets = Record<string, { firstLoad: number; withFormEngine?: number }>;
export type Parts = Record<string, ShippedPart>;

const ENGINE = '@getodk/xforms-engine';

/** The scripts and styles that a page names, as paths inside the website. */
export function filesNamedIn(html: string, page: string): string[] {
    const files: string[] = [];
    for (const [tag] of html.matchAll(/<(?:script|link)\b[^>]*>/gi)) {
        const rel = /\srel=["']?([\w-]+)/i.exec(tag)?.[1] ?? 'script';
        const address = /\s(?:src|href)=["']([^"']+)/i.exec(tag)?.[1];
        if (address && ['script', 'modulepreload', 'stylesheet', 'preload'].includes(rel)) {
            files.push(posix.join(address.startsWith('/') ? '' : posix.dirname(page), address));
        }
    }
    return files.map((file) => file.replace(/^\//, ''));
}

/** Checks every page: a table, and what is wrong. */
export function checkSizes(dist: string, parts: Parts, budgets: Budgets) {
    const problems: string[] = [];
    const lines = [
        '## Size of the website',
        '',
        '| Page | kB that a browser fetches (gzip) | Allowed |',
        '|---|---|---|',
    ];

    const pages = readdirSync(dist, { recursive: true, encoding: 'utf8' })
        .map((file) => file.replaceAll('\\', '/'))
        .filter((file) => file.endsWith('.html'));
    for (const page of pages) if (!budgets[page]) problems.push(`${page} has no budget`);

    const load = (start: string[]): number => {
        const files = new Set(start);
        for (const file of files) for (const next of parts[file]?.imports ?? []) files.add(next);
        let size = 0;
        for (const file of files) {
            if (existsSync(join(dist, file))) size += sentSize(join(dist, file));
            else problems.push(`${file} is not in the built website`);
        }
        return size / 1000;
    };
    const compare = (what: string, size: number, allowed: number) => {
        lines.push(`| ${what} | ${size.toFixed(1)} | ${allowed} |`);
        if (size > allowed) problems.push(`${what} is ${size.toFixed(1)} kB; the budget is ${allowed} kB`);
    };

    const engine = Object.keys(parts).filter((file) => parts[file]?.packages.includes(ENGINE));
    for (const [page, budget] of Object.entries(budgets)) {
        if (!pages.includes(page)) {
            problems.push(`${page} is not in the built website`);
            continue;
        }
        const first = [page, ...filesNamedIn(readFileSync(join(dist, page), 'utf8'), page)];
        compare(page, load(first), budget.firstLoad);
        if (budget.withFormEngine && engine.length) {
            compare(`${page} with the form engine`, load([...first, ...engine]), budget.withFormEngine);
        }
    }
    if (!engine.length) lines.push('', 'The form engine is not in the website yet.');
    return { report: lines.join('\n') + '\n', problems };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
    const web = fileURLToPath(new URL('..', import.meta.url));
    const read = (file: string) => JSON.parse(readFileSync(join(web, file), 'utf8'));
    const workers = existsSync(join(web, 'shipped-workers.json')) ? read('shipped-workers.json') : {};
    const { report, problems } = checkSizes(
        join(web, '../server/internal/webui/dist'),
        { ...read('shipped.json'), ...workers },
        read('size-budgets.json').pages,
    );
    console.log(report);
    for (const problem of problems) console.error(`error: ${problem}`);
    if (process.argv[2]) appendFileSync(process.argv[2], report + problems.map((p) => `- ${p}\n`).join(''));
    process.exitCode = problems.length ? 1 : 0;
}
