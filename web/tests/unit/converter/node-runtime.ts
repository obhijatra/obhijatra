// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { loadPyodide } from 'pyodide';
import { buildConverter } from '../../../../converter/build.mjs';
import { EMPTY_LOCK, Runtime } from '../../../src/converter/runtime';

export const repository = fileURLToPath(new URL('../../../../', import.meta.url));

/**
 * Builds the converter when it is out of date and starts it in Node: the same Pyodide and the same
 * compiled Python code as in the browser. The folders converter/, contracts/ and strings/ are in
 * /repository.
 */
export async function startInNode(): Promise<{ runtime: Runtime; shipped: string }> {
    const { folder } = await buildConverter();
    const shipped = `${repository}web/public/tools/${folder}/`;
    const code = new Uint8Array(await readFile(`${shipped}python.zip`));
    const pyodide = `${repository}web/node_modules/pyodide/`;
    const runtime = await Runtime.start(loadPyodide, pyodide, code, EMPTY_LOCK);
    const { files } = runtime;
    for (const name of ['converter', 'contracts', 'strings']) {
        files.mkdirTree(`/repository/${name}`);
        files.mount(files.filesystems.NODEFS, { root: `${repository}${name}` }, `/repository/${name}`);
    }
    runtime.run('import sys; sys.dont_write_bytecode = True; sys.path.append("/repository/converter")');
    return { runtime, shipped };
}
