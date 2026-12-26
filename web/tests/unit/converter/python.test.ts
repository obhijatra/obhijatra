// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Runs the converter as the browser gets it: the same Pyodide, the compiled Python code and the
// calls from TypeScript. The first run downloads pyxform and its libraries (see converter/build.mjs).

import { readFile } from 'node:fs/promises';
import { describe, expect, it } from 'vitest';
import { buildConverter } from '../../../../converter/build.mjs';
import bundle from '../../../../converter/bundle.json';
import { EMPTY_LOCK } from '@/converter/runtime';
import { WORKBOOK_SCHEMA, type Workbook } from '@/converter/types';
import { startInNode } from './node-runtime';

const { runtime, shipped } = await startInNode();

describe('the Python tests in the Python of the browser', () => {
    const names = runtime.run(`
import unittest

def _all(suite):
    for test in suite:
        if isinstance(test, unittest.TestSuite):
            yield from _all(test)
        else:
            yield test

_suite = unittest.defaultTestLoader.discover("/repository/converter/tests", top_level_dir="/repository/converter")
_tests = {test.id().removeprefix("tests."): test for test in _all(_suite)}
"\\n".join(_tests)
`) as string;

    it.each(names.split('\n'))(
        '%s',
        (name) => {
            const failures = runtime.run(`
_result = unittest.TestResult()
_tests[${JSON.stringify(name)}].run(_result)
"\\n".join(text for _, text in _result.errors + _result.failures)
`);
            expect(failures).toBe('');
        },
        120_000,
    );

    it('tests the compiled package, not its source', () => {
        const place = runtime.run('import obhijatra_converter.numfmt as m; m.__file__');
        expect(place).toBe('/converter/obhijatra_converter/numfmt.pyc');
    });
});

describe('the calls from TypeScript', () => {
    const workbook: Workbook = {
        schema: WORKBOOK_SCHEMA,
        sheets: [
            {
                name: 'survey',
                role: 'survey',
                columns: [{ header: 'type' }, { header: 'name' }, { header: 'label' }],
                rows: [{ cells: ['text', 'full_name', 'আপনার নাম কী? 🙂'] }],
            },
        ],
    };

    it('converts a workbook', () => {
        const result = runtime.convertModel(workbook, { fileName: 'Visit 1.xlsx', today: '2026-12-26' });
        expect(result.ok).toBe(true);
        expect(result.xform).toContain('<label>আপনার নাম কী? 🙂</label>');
        expect(result.settings).toEqual({ formId: 'Visit_1', version: '2026122601', title: 'Visit_1' });
        expect(result.workbook).toBe(workbook);
        expect(result.changes.map((change) => change.code)).toEqual(['form_id', 'version']);
    });

    it('writes a workbook, reads it back and converts the file', () => {
        const written = runtime.writeFile(workbook);
        if (!('bytes' in written)) throw new Error('not written');
        expect(runtime.readFile(written.bytes, 'a.xlsx')).toEqual({
            workbook: { ...workbook, fileName: 'a.xlsx' },
            problems: [],
        });
        const result = runtime.convertFile(written.bytes, { today: '2026-12-26' });
        expect(result.ok).toBe(true);
        expect(result.workbook).toEqual(workbook);
        expect(result.settings?.formId).toBe('form');
    });

    it('answers with problems when a file or a workbook is wrong', () => {
        const nothing = new Uint8Array();
        expect(runtime.convertFile(nothing, {})).toMatchObject({ ok: false, xform: null, workbook: null });
        expect(runtime.readFile(nothing)).toMatchObject({
            workbook: null,
            problems: [{ code: 'file_empty' }],
        });
        const broken = { ...workbook, sheets: [] };
        expect(runtime.writeFile(broken)).toMatchObject({ problems: [{ code: 'workbook_invalid' }] });
    });
});

describe('the files we ship', () => {
    it('are the ones that are pinned', async () => {
        expect(EMPTY_LOCK.info).toEqual({
            arch: 'wasm32',
            platform: bundle.pyodide.platform,
            abi_version: bundle.pyodide.abi,
            python: bundle.pyodide.python,
            version: bundle.pyodide.version,
        });
        const licences = await readFile(`${shipped}licences.txt`, 'utf8');
        for (const { name, version } of [{ name: 'Pyodide', ...bundle.pyodide }, ...bundle.wheels]) {
            expect(licences).toContain(`${name} ${version}`);
        }
        // Compiling takes away the comment that named the authors of this part.
        expect(licences).toMatch(/^ {2}Copyright .* Emory University Libraries$/m);
        expect(licences).toContain('Licensed under the Apache License, Version 2.0');
    });

    it('stay small', async () => {
        const { files } = await buildConverter();
        const total = Object.values(files).reduce((sum, size) => sum + size, 0);
        expect(total).toBeLessThan(9 * 1024 * 1024);
    });
});
