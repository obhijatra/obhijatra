// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { brotliCompressSync, constants, gzipSync } from 'node:zlib';
import type { Plugin } from 'vite';
import { buildsInto } from './vite-service-worker.ts';

/** Pictures, fonts and archives are small already. */
const WORTH_IT = /\.(html|css|js|mjs|json|svg|txt|wasm|webmanifest)$/;

/**
 * Lays smaller copies beside the files: .br for connections with HTTPS, and .gz for all. The server
 * sends them as they are (server/internal/webui/files.go), so a small computer has nothing to pack.
 */
export function pack(dist: string): void {
    for (const file of readdirSync(dist, { recursive: true, encoding: 'utf8' })) {
        if (!WORTH_IT.test(file)) continue;
        const path = join(dist, file);
        const content = readFileSync(path);
        const params = { [constants.BROTLI_PARAM_SIZE_HINT]: content.length };
        const copies = { br: brotliCompressSync(content, { params }), gz: gzipSync(content, { level: 9 }) };
        for (const [ending, copy] of Object.entries(copies))
            if (copy.length < content.length) writeFileSync(`${path}.${ending}`, copy);
    }
}

/** What a visitor receives of a file whose browser takes only gzip. */
export const sentSize = (path: string): number =>
    readFileSync(existsSync(`${path}.gz`) ? `${path}.gz` : path).length;

/** Packs the website when everything else is written. */
export function packed(dist: string): Plugin {
    return {
        name: 'obhijatra-packed',
        apply: buildsInto(dist),
        closeBundle: { order: 'post', sequential: true, handler: () => pack(dist) },
    };
}
