// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Large to download, so load this file with import() only.
import { Decrypter } from 'age-encryption';
import { NOT_THIS_KEY } from './content';
import type { Bytes } from './encoding';

let last: { secret: string; decrypter: Decrypter } | undefined;

/** Opens one sealed file that fits into memory: answers, or a picture. */
export async function open(secret: string, sealed: Bytes): Promise<Bytes> {
    if (last?.secret !== secret) {
        const decrypter = new Decrypter();
        decrypter.addIdentity(secret);
        last = { secret, decrypter };
    }
    try {
        return (await last.decrypter.decrypt(sealed)) as Bytes;
    } catch (e) {
        if (e instanceof Error && e.message.startsWith('no identity matched')) throw new Error(NOT_THIS_KEY);
        throw e;
    }
}
