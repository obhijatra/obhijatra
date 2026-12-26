// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { strToU8, Zip, ZipDeflate, ZipPassThrough } from 'fflate';

const PART = 4_000_000;

/**
 * Writes a ZIP file part by part. What is finished is handed to the browser, which may move it out
 * of the memory; only the result is a file that can be saved.
 */
export class ZipFile {
    private readonly parts: Blob[] = [];
    private fresh: BlobPart[] = [];
    private waiting = 0;
    private readonly zip = new Zip();
    private readonly done: Promise<Blob>;

    constructor() {
        this.done = new Promise((finish, fail) => {
            this.zip.ondata = (error, bytes, last) => {
                if (error) return fail(error);
                this.fresh.push(bytes as Uint8Array<ArrayBuffer>);
                this.waiting += bytes.length;
                if (!last && this.waiting < PART) return;
                this.parts.push(new Blob(this.fresh));
                this.fresh = [];
                this.waiting = 0;
                if (last) finish(new Blob(this.parts, { type: 'application/zip' }));
            };
        });
        // Whoever waits for the end hears of it; before that it must not count as an error of the page.
        this.done.catch(() => {});
    }

    /** Begins a file of text; several can be written at the same time. */
    text(name: string): (text: string, last?: boolean) => void {
        const file = new ZipDeflate(name, { level: 3 });
        this.zip.add(file);
        return (text, last = false) => file.push(strToU8(text), last);
    }

    /** Adds a whole file as it is: pictures, sound and films are packed already. */
    add(name: string, bytes: Uint8Array): void {
        const file = new ZipPassThrough(name);
        this.zip.add(file);
        file.push(bytes, true);
    }

    end(): Promise<Blob> {
        this.zip.end();
        return this.done;
    }
}
