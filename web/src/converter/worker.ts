// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/// <reference lib="webworker" />
import type { loadPyodide } from 'pyodide';
import { CODE, Download, NetworkError } from './download';
import type { Bundle, Failure, Job, Request, Response } from './protocol';
import { EMPTY_LOCK, Runtime } from './runtime';

// A form needs about 100 MB. A phone that is asked for much more kills the whole browser, so the
// converter gives up before that.
const MEMORY_LIMIT = 512 * 1024 * 1024;
const PAGE = 64 * 1024;

declare const self: DedicatedWorkerGlobalScope;

let runtime: Runtime | undefined;
let memoryInUse = 0;

// Pyodide begins to fetch its large files before it waits for them. When the network fails, the error
// also arrives below; here it only must not be reported a second time, as a fault of the program.
self.addEventListener('unhandledrejection', (event) => {
    if (event.reason instanceof NetworkError) event.preventDefault();
});

self.onmessage = async (event: MessageEvent<Request>) => {
    const { id } = event.data;
    try {
        if ('bundle' in event.data) {
            await load(event.data.bundle);
            answer({ type: 'loaded', id });
        } else {
            const result = work(event.data.job);
            answer({ type: 'done', id, answer: result, memory: memoryInUse });
        }
    } catch (error) {
        answer({ type: 'failed', id, failure: kindOf(error), message: String(error).trim().slice(-500) });
    }
};

function answer(message: Response): void {
    self.postMessage(message);
}

async function load(bundle: Bundle): Promise<void> {
    limitMemory();
    const broken = machineCodeBroken();
    const browserFetch = self.fetch.bind(self);
    const download = new Download(bundle, (progress) => answer({ type: 'progress', progress }), browserFetch);
    self.fetch = download.fetch;
    const code = download.bytes(CODE);
    let loader: { loadPyodide: typeof loadPyodide };
    try {
        // Pyodide imports the second one itself, but does not say when only the network has failed.
        const scripts = download.scriptURLs.map((url) => import(/* @vite-ignore */ url));
        [loader] = (await Promise.all(scripts)) as [typeof loader, unknown];
    } catch (error) {
        // A script that arrived but that the browser cannot read is not the network's fault.
        throw error instanceof SyntaxError ? error : new NetworkError(String(error));
    }
    const started = async (...options: Parameters<typeof loadPyodide>) => {
        const python = await loader.loadPyodide(...options);
        download.scriptsArrived();
        const { total } = download;
        answer({ type: 'progress', progress: { phase: 'start', loaded: total, total } });
        return python;
    };
    const start = Runtime.start(started as typeof loadPyodide, bundle.base, await code, EMPTY_LOCK);
    try {
        runtime = await Promise.race([start, broken]);
    } catch (error) {
        throw download.failure ?? error;
    }
    self.fetch = browserFetch;
}

/**
 * Fails when the machine code does not arrive or the browser cannot run it. Pyodide itself only
 * writes that in the console and then waits for ever.
 */
function machineCodeBroken(): Promise<never> {
    return new Promise((_, reject) => {
        for (const step of ['instantiateStreaming', 'instantiate'] as const) {
            const original = WebAssembly[step] as (...args: unknown[]) => Promise<unknown>;
            const watched = (...args: unknown[]) =>
                original.apply(WebAssembly, args).catch((error: unknown) => {
                    reject(error);
                    return new Promise(() => {});
                });
            Object.assign(WebAssembly, { [step]: watched });
        }
    });
}

function work(job: Job) {
    if (!runtime) throw new Error('The converter is not loaded');
    switch (job.op) {
        case 'convertFile':
            return runtime.convertFile(job.data, job.options);
        case 'convertModel':
            return runtime.convertModel(job.workbook, job.options);
        case 'readFile':
            return runtime.readFile(job.data, job.fileName);
        case 'writeFile':
            return runtime.writeFile(job.workbook);
    }
}

/** Refuse to grow beyond the limit; Python then stops with a MemoryError. */
function limitMemory(): void {
    const grow = WebAssembly.Memory.prototype.grow;
    WebAssembly.Memory.prototype.grow = function (pages: number): number {
        const wanted = this.buffer.byteLength + pages * PAGE;
        if (wanted > MEMORY_LIMIT) throw new RangeError('memory limit');
        memoryInUse = wanted;
        return grow.call(this, pages);
    };
}

// What a browser says that lacks something Pyodide needs.
const TOO_OLD = [
    SyntaxError,
    ReferenceError,
    TypeError,
    WebAssembly.CompileError,
    WebAssembly.LinkError,
] as const;

function kindOf(error: unknown): Failure {
    if (error instanceof NetworkError) return 'network';
    if (!runtime && TOO_OLD.some((kind) => error instanceof kind)) return 'browser';
    const text = String(error);
    if (text.includes('MemoryError')) return 'memory';
    if (text.includes('RecursionError') || error instanceof RangeError) return 'depth';
    return 'crash';
}
