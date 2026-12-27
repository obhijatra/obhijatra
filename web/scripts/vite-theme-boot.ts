// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import type { Plugin } from 'vite';

/**
 * Puts the theme script at the top of every page as a plain blocking file. As a module it would run
 * after the first paint, and written into the page the security policy would refuse it.
 */
export function themeBoot(file: string): Plugin {
    let address = '';
    return {
        name: 'obhijatra-theme-boot',
        configResolved(config) {
            if (config.command === 'serve') address = `/@fs${file}?raw-script`;
        },
        configureServer(server) {
            server.middlewares.use((req, res, next) => {
                if (req.url !== address) return next();
                res.setHeader('Content-Type', 'text/javascript');
                res.end(readFileSync(file));
            });
        },
        buildStart() {
            if (address.startsWith('/@fs')) return;
            const source = smaller(readFileSync(file, 'utf8'));
            const hash = createHash('sha256').update(source).digest('hex').slice(0, 8);
            address = `/assets/theme-${hash}.js`;
            this.emitFile({ type: 'asset', fileName: address.slice(1), source });
        },
        transformIndexHtml: () => [{ tag: 'script', attrs: { src: address }, injectTo: 'head-prepend' }],
    };
}

/** Drops comments and indentation; the file is small enough that nothing more is worth it. */
function smaller(source: string): string {
    return source
        .replace(/\/\*[\s\S]*?\*\//g, '')
        .replace(/^\s*\/\/.*$/gm, '')
        .replace(/^\s+/gm, '');
}
