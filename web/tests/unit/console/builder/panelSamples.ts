// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { loadPyodide } from 'pyodide';
import type { Workbook } from '@/converter/types';
import { EMPTY_LOCK, Runtime } from '@/converter/runtime';
import { buildConverter } from '../../../../../converter/build.mjs';

/**
 * Every sample form of the converter as a workbook, also those with mistakes in them. startInNode() in
 * tests/unit/converter finds its folders by an address, which stands for something else in a test that has a page.
 */
export async function sampleForms(): Promise<[name: string, book: Workbook][]> {
    const repository = join(dirname(import.meta.filename), '../../../../..');
    const { folder } = await buildConverter();
    const code = new Uint8Array(await readFile(join(repository, 'web/public/tools', folder, 'python.zip')));
    const pyodide = `${join(repository, 'web/node_modules/pyodide')}/`;
    const { files, run } = await started(pyodide, code);
    files.mkdirTree('/repository/converter');
    files.mount(files.filesystems.NODEFS, { root: join(repository, 'converter') }, '/repository/converter');
    return JSON.parse(
        run(`
import json, sys
sys.dont_write_bytecode = True
sys.path.append("/repository/converter")
from samples import BROKEN, GOOD, spreadsheet
from obhijatra_converter.read import read_workbook
json.dumps([[s.name, read_workbook(spreadsheet(s), s.name + ".xlsx")] for s in (*GOOD, *BROKEN)])
`),
    ) as [string, Workbook][];
}

async function started(pyodide: string, code: Uint8Array<ArrayBuffer>) {
    const runtime = await Runtime.start(loadPyodide, pyodide, code, EMPTY_LOCK);
    return { files: runtime.files, run: (text: string) => runtime.run(text) as string };
}
