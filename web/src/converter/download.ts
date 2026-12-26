// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Bundle } from './protocol';
import type { LoadProgress } from './types';

/** Where the Python code of this converter and its two helpers are in the bundle. */
export const CODE = 'python.zip';
const LOADER = 'pyodide.mjs';
const ENGINE = 'pyodide.asm.mjs';
const MACHINE_CODE = 'pyodide.asm.wasm';
const SHIPPED = [LOADER, ENGINE, `${MACHINE_CODE}.gz`, 'python_stdlib.zip', CODE];

export class NetworkError extends Error {}

/** Fetches the converter's files, counts their bytes and unpacks the large one. */
export class Download {
    private readonly received = new Map<string, number>();
    readonly total: number;
    /** Set when a file could not be fetched, also when the connection was lost in the middle of it. */
    failure: NetworkError | undefined;

    constructor(
        private readonly bundle: Bundle,
        private readonly report: (progress: LoadProgress) => void,
        private readonly get: typeof fetch,
    ) {
        this.total = SHIPPED.reduce((sum, name) => sum + this.size(name), 0);
    }

    /** The script that starts Pyodide, and the one it fetches next. */
    get scriptURLs(): [string, string] {
        return [this.bundle.base + LOADER, this.bundle.base + ENGINE];
    }

    /** The two scripts are loaded by the browser itself, so they only count once they are there. */
    scriptsArrived(): void {
        for (const name of [LOADER, ENGINE]) this.count(name, this.size(name));
    }

    async bytes(name: string): Promise<Uint8Array> {
        const response = await this.fetch(this.bundle.base + name);
        return new Uint8Array(await response.arrayBuffer());
    }

    /**
     * What Pyodide uses instead of the browser's fetch. It asks for pyodide.asm.wasm; our server has
     * the same bytes packed with gzip, because it sends files as they are and this one is 9.6 MB.
     */
    readonly fetch = async (input: RequestInfo | URL): Promise<Response> => {
        const address = String(input instanceof Request ? input.url : input);
        const name = address.slice(address.lastIndexOf('/') + 1);
        if (name !== MACHINE_CODE) return this.counted(address, name);
        const packed = await this.counted(`${address}.gz`, `${name}.gz`);
        const body = await unpacked(packed.body!);
        return new Response(body, { headers: { 'content-type': 'application/wasm' } });
    };

    private async counted(address: string, name: string): Promise<Response> {
        let response: Response;
        try {
            response = await this.get(address);
        } catch (error) {
            throw this.failed(name, error);
        }
        if (!response.ok || !response.body) throw this.failed(name, response.status);
        const reader = response.body.getReader();
        let received = 0;
        const body = new ReadableStream<Uint8Array>({
            pull: async (controller) => {
                const { done, value } = await reader.read().catch((error: unknown) => {
                    throw this.failed(name, error);
                });
                if (done) return controller.close();
                received += value.byteLength;
                this.count(name, received);
                controller.enqueue(value);
            },
            cancel: (reason) => reader.cancel(reason),
        });
        return new Response(body, { status: response.status, headers: response.headers });
    }

    private failed(name: string, why: unknown): NetworkError {
        return (this.failure ??= new NetworkError(`${name}: ${String(why)}`));
    }

    private count(name: string, bytes: number): void {
        this.received.set(name, Math.min(bytes, this.size(name)));
        const loaded = [...this.received.values()].reduce((sum, size) => sum + size, 0);
        this.report({ phase: 'download', loaded, total: this.total });
    }

    private size(name: string): number {
        return this.bundle.files[name] ?? 0;
    }
}

/** Unpack a gzip stream, unless a server on the way has already done so. */
async function unpacked(stream: ReadableStream<Uint8Array>): Promise<ReadableStream<Uint8Array>> {
    const [ahead, whole] = stream.tee();
    const reader = ahead.getReader();
    const first = (await reader.read()).value;
    void reader.cancel();
    const isPacked = first?.[0] === 0x1f && first[1] === 0x8b;
    if (!isPacked) return whole;
    return whole.pipeThrough(new DecompressionStream('gzip') as TransformStream<Uint8Array, Uint8Array>);
}
