// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { extname, join, normalize } from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';
import { repository, startInNode } from '../node-runtime';

const page = fileURLToPath(new URL('./page/', import.meta.url));
const site = `${repository}web/test-results/converter-site/`;
const TYPES: Record<string, string> = {
    '.html': 'text/html; charset=utf-8',
    '.js': 'text/javascript; charset=utf-8',
    '.mjs': 'text/javascript; charset=utf-8',
    '.wasm': 'application/wasm',
};

/** Builds the test page and the samples, and serves them the way our own server does. */
export default async function setup(): Promise<() => void> {
    await rm(site, { recursive: true, force: true });
    await build({
        configFile: `${repository}web/vite.config.ts`,
        root: page,
        publicDir: `${repository}web/public`,
        logLevel: 'warn',
        build: { outDir: site, rolldownOptions: { input: `${page}index.html` } },
    });
    await writeSamples();
    const server = await serve(await ourRules());
    process.env.CONVERTER_SITE = `http://127.0.0.1:${(server.address() as AddressInfo).port}/`;
    return () => server.close();
}

/** The sample spreadsheets are described in Python; the converter's own Python writes them. */
async function writeSamples(): Promise<void> {
    const { runtime } = await startInNode();
    await mkdir(`${site}samples`, { recursive: true });
    const names = runtime.run(`
import samples
_files = {s.name: samples.spreadsheet(s) for s in (*samples.GOOD, *samples.BROKEN)}
"\\n".join(_files)
`) as string;
    for (const name of names.split('\n')) {
        const content = runtime.run(`_files[${JSON.stringify(name)}]`) as { toJs(): Uint8Array };
        await writeFile(`${site}samples/${name}.xlsx`, content.toJs());
    }
    const good = runtime.run('"\\n".join(s.name for s in samples.GOOD)') as string;
    await writeFile(`${site}samples/good.txt`, good);
}

/** The security rules exactly as server/internal/webui sends them. */
async function ourRules(): Promise<string> {
    const source = await readFile(`${repository}server/internal/webui/webui.go`, 'utf8');
    const constant = /const csp = ((?:"[^"]*"[\s+]*)+)/.exec(source)?.[1];
    if (!constant) throw new Error('The security rules are no longer in webui.go');
    return [...constant.matchAll(/"([^"]*)"/g)].map((part) => part[1]).join('');
}

async function serve(rules: string): Promise<Server> {
    let sent: Record<string, number> = {};
    const server = createServer((request, response) => {
        const path = normalize(decodeURIComponent(new URL(request.url ?? '/', 'http://x').pathname));
        const name = path === '/' ? 'index.html' : path.slice(1);
        if (name === 'sent') {
            // What the browser fetched since the last question.
            response.end(JSON.stringify(sent));
            sent = {};
            return;
        }
        readFile(join(site, name)).then(
            (content) => {
                sent[name] = (sent[name] ?? 0) + content.length;
                const keep = /^(assets|tools)\//.test(name);
                response.writeHead(200, {
                    'content-security-policy': rules,
                    'cross-origin-opener-policy': 'same-origin',
                    'x-content-type-options': 'nosniff',
                    'content-type': TYPES[extname(name)] ?? 'application/octet-stream',
                    'content-length': content.length,
                    'cache-control': keep ? 'public, max-age=31536000, immutable' : 'no-cache',
                });
                response.end(content);
            },
            () => response.writeHead(404).end(),
        );
    });
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
    return server;
}
