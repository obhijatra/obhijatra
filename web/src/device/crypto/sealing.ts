// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Large to download, so load this file with import() only.
import { Encrypter } from 'age-encryption';
import { createSHA256 } from 'hash-wasm';
import type { Bytes } from './encoding';

export interface Digest {
    sha256: string;
    size: number;
}

export interface Sealed {
    /** The file as it was. */
    plain: Digest;
    /** The file as it will be sent. */
    sealed: Digest;
}

export type Read = () => Promise<Bytes | null>;
export type Write = (piece: Bytes) => Promise<void>;

/** Sealed bytes are handed over in pieces of this size; the last one may be smaller. */
export const pieceSize = 1 << 20;

/**
 * Seals one file with age to hybrid post-quantum recipients. It reads and writes piece by piece, so
 * a long video needs no more memory than a photo.
 */
export async function seal(recipients: string[], read: Read, write: Write): Promise<Sealed> {
    const encrypter = new Encrypter();
    for (const r of recipients) {
        if (!r.startsWith('age1pq1')) throw new Error('not a hybrid recipient');
        encrypter.addRecipient(r);
    }
    const plain = await counter();
    const sealed = await counter();
    const source = new ReadableStream<Uint8Array>({
        async pull(controller) {
            const piece = await read();
            if (!piece) return controller.close();
            plain.add(piece);
            controller.enqueue(piece);
        },
    });
    const out = (await encrypter.encrypt(source)).getReader();
    let piece = new Uint8Array(pieceSize);
    let used = 0;
    for (let next = await out.read(); !next.done; next = await out.read()) {
        for (let rest = next.value; rest.length > 0;) {
            const n = Math.min(rest.length, pieceSize - used);
            piece.set(rest.subarray(0, n), used);
            used += n;
            rest = rest.subarray(n);
            if (used === pieceSize) {
                sealed.add(piece);
                await write(piece);
                // The writer may have taken the memory away with it.
                piece = new Uint8Array(pieceSize);
                used = 0;
            }
        }
    }
    if (used > 0) {
        const last = piece.slice(0, used);
        sealed.add(last);
        await write(last);
    }
    return { plain: plain.done(), sealed: sealed.done() };
}

async function counter() {
    const hasher = await createSHA256();
    let size = 0;
    return {
        add(piece: Uint8Array) {
            hasher.update(piece);
            size += piece.length;
        },
        done: (): Digest => ({ sha256: hasher.digest('hex'), size }),
    };
}
