// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Large to download, so load this file with import() only.
import { argon2id } from 'hash-wasm';
import type { Bytes } from './encoding';

export interface StretchCost {
    /** Memory in KiB. */
    memory: number;
    passes: number;
    lanes: number;
}

/** Argon2id: turns a PIN into 32 bytes, slowly on purpose. */
export async function stretch(pin: string, salt: Bytes, cost: StretchCost): Promise<Bytes> {
    const out = await argon2id({
        password: pin,
        salt,
        memorySize: cost.memory,
        iterations: cost.passes,
        parallelism: cost.lanes,
        hashLength: 32,
        outputType: 'binary',
    });
    return new Uint8Array(out);
}
