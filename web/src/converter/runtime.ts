// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { PyodideAPI, loadPyodide as LoadPyodide } from 'pyodide';
import type { ConvertOptions, ConvertResult, ReadResult, Workbook } from './types';

/** The functions of converter/python/obhijatra_converter/api.py. */
interface PythonApi {
    convert_file(data: unknown, options: string): string;
    convert_model(workbook: string, options: string): string;
    read_file(data: unknown, fileName: string | undefined): string;
    write_file(workbook: string): { get(index: number): unknown; destroy(): void };
}

export type WriteAnswer = { bytes: Uint8Array } | { problems: ReadResult['problems'] };

/** The converter in a running Python. The web worker and the tests in Node both use it. */
export class Runtime {
    private constructor(
        private readonly python: PyodideAPI,
        private readonly api: PythonApi,
    ) {}

    /**
     * Start Python and load the converter.
     *
     * @param loadPyodide from pyodide.mjs
     * @param indexURL the folder of Pyodide's files, with a "/" at the end
     * @param code the content of python.zip
     */
    static async start(
        loadPyodide: typeof LoadPyodide,
        indexURL: string,
        code: Uint8Array,
        lock: object,
    ): Promise<Runtime> {
        const python = await loadPyodide({
            indexURL,
            // Pyodide would otherwise look for packages at a public address. We need none.
            packageBaseUrl: indexURL,
            lockFileContents: Promise.resolve(JSON.stringify(lock)),
            // The same form must give the same bytes every time.
            env: { PYTHONHASHSEED: '0', HOME: '/home/pyodide' },
            stdout: () => {},
            stderr: () => {},
        });
        python.unpackArchive(code, 'zip', { extractDir: '/converter' });
        python.runPython('import sys; sys.path.insert(0, "/converter")');
        return new Runtime(python, python.pyimport('obhijatra_converter.api') as PythonApi);
    }

    convertFile(data: Uint8Array, options: ConvertOptions): ConvertResult {
        const answer = this.withBytes(data, (bytes) => this.api.convert_file(bytes, JSON.stringify(options)));
        return JSON.parse(answer) as ConvertResult;
    }

    convertModel(workbook: Workbook, options: ConvertOptions): ConvertResult {
        const answer = this.api.convert_model(JSON.stringify(workbook), JSON.stringify(options));
        return { ...(JSON.parse(answer) as ConvertResult), workbook };
    }

    readFile(data: Uint8Array, fileName?: string): ReadResult {
        return JSON.parse(this.withBytes(data, (bytes) => this.api.read_file(bytes, fileName))) as ReadResult;
    }

    writeFile(workbook: Workbook): WriteAnswer {
        const answer = this.api.write_file(JSON.stringify(workbook));
        const problems = answer.get(0) as string;
        const bytes = answer.get(1) as { toJs(): Uint8Array; destroy(): void } | undefined;
        answer.destroy();
        if (!bytes) return { problems: JSON.parse(problems) as ReadResult['problems'] };
        const copy = bytes.toJs();
        bytes.destroy();
        return { bytes: copy };
    }

    /** Run Python of a test. */
    run(code: string): unknown {
        return this.python.runPython(code);
    }

    get files(): PyodideAPI['FS'] {
        return this.python.FS;
    }

    private withBytes(data: Uint8Array, use: (bytes: unknown) => string): string {
        const bytes = this.python.toPy(data) as { destroy(): void };
        try {
            return use(bytes);
        } finally {
            bytes.destroy();
        }
    }
}

/** Pyodide wants a list of its packages and checks its versions against it; ours is empty. */
export const EMPTY_LOCK = {
    info: {
        arch: 'wasm32',
        platform: 'emscripten_5_0_3',
        abi_version: '2026_0',
        python: '3.14.2',
        version: '314.0.8',
    },
    packages: {},
};
