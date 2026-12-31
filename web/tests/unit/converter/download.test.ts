// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { gzipSync } from 'node:zlib';
import { describe, expect, it } from 'vitest';
import { Download, NetworkError } from '@/converter/download';
import type { LoadProgress } from '@/converter/types';

const machineCode = new Uint8Array(200_000).map((_, i) => (i * 7) % 251);
const packed = new Uint8Array(gzipSync(machineCode));
const base = 'https://example.org/tools/converter-1/';
const files = {
    'pyodide.mjs': 10,
    'pyodide.asm.mjs': 20,
    'pyodide.asm.wasm.gz': packed.length,
    'python_stdlib.zip': 30,
    'python.zip': 40,
    'household-visit.xlsx': 1000,
};

function download(answer: (url: string) => BodyInit | number) {
    const seen: LoadProgress[] = [];
    const asked: string[] = [];
    const get = (async (url: string) => {
        asked.push(url);
        const body = answer(url);
        return typeof body === 'number'
            ? new Response('sorry', { status: body })
            : new Response(body, { status: 200 });
    }) as typeof fetch;
    return { it: new Download({ base, files }, (progress) => seen.push(progress), get), seen, asked };
}

describe('Download', () => {
    it.each([
        ['as we store it', packed],
        ['unpacked by a server on the way', machineCode],
    ])('gives Pyodide the unpacked machine code: %s', async (_, sent) => {
        const { it: files, asked } = download(() => sent);
        const response = await files.fetch(`${base}pyodide.asm.wasm`);
        expect(asked).toEqual([`${base}pyodide.asm.wasm.gz`]);
        expect(response.headers.get('content-type')).toBe('application/wasm');
        const bytes = new Uint8Array(await response.arrayBuffer());
        expect(Buffer.from(bytes).equals(Buffer.from(machineCode))).toBe(true);
    });

    it('counts what has arrived, without the templates', async () => {
        const total = packed.length + 100;
        const { it: files, seen } = download((url) =>
            url.endsWith('.gz') ? packed : new Uint8Array(url.endsWith('python.zip') ? 40 : 30),
        );
        await files.bytes('python.zip');
        expect(seen.at(-1)).toEqual({ phase: 'download', loaded: 40, total });
        await (await files.fetch(`${base}python_stdlib.zip`)).arrayBuffer();
        await (await files.fetch(`${base}pyodide.asm.wasm`)).arrayBuffer();
        files.scriptsArrived();
        expect(seen.at(-1)).toEqual({ phase: 'download', loaded: total, total });
    });

    it('says when a file cannot be fetched', async () => {
        await expect(download(() => 404).it.bytes('python.zip')).rejects.toBeInstanceOf(NetworkError);
        const offline = download(() => {
            throw new TypeError('Failed to fetch');
        });
        await expect(offline.it.fetch(`${base}pyodide.asm.wasm`)).rejects.toBeInstanceOf(NetworkError);
        expect(offline.it.failure).toBeInstanceOf(NetworkError);
    });

    it('says when the connection is lost in the middle of a file', async () => {
        const half = [packed.slice(0, 1000)];
        const { it: files, seen } = download(
            () =>
                new ReadableStream({
                    pull(controller) {
                        const part = half.pop();
                        if (part) controller.enqueue(part);
                        else controller.error(new TypeError('network error'));
                    },
                }),
        );
        const response = await files.fetch(`${base}pyodide.asm.wasm`);
        await expect(response.arrayBuffer()).rejects.toThrow();
        expect(files.failure?.message).toBe('pyodide.asm.wasm.gz: TypeError: network error');
        expect(seen.at(-1)?.loaded).toBe(1000);
    });
});
