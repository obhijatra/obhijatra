// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const web = fileURLToPath(new URL('../..', import.meta.url));
const server = fileURLToPath(new URL('../../../server', import.meta.url));

/**
 * Builds the website and the server with the website in it, as people get them. With
 * OBHIJATRA_E2E_SERVER, the path of a program that is built already, it uses that one.
 */
export default function build(): (() => void) | undefined {
    if (process.env.OBHIJATRA_E2E_SERVER) return undefined;
    const folder = mkdtempSync(join(tmpdir(), 'obhijatra-e2e-'));
    const program = join(folder, 'obhijatra');
    const run = (cwd: string, command: string, ...args: string[]) =>
        execFileSync(command, args, { cwd, stdio: 'inherit' });
    run(web, 'npm', 'run', '--silent', 'converter');
    run(web, 'npx', 'vite', 'build', '--logLevel', 'warn');
    run(server, 'go', 'build', '-o', program, './cmd/obhijatra');
    process.env.OBHIJATRA_E2E_SERVER = program;
    return () => rmSync(folder, { recursive: true, force: true });
}
