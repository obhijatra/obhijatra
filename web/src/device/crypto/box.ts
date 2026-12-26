// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { DeviceError } from '../errors';
import { type Bytes, concat, text, utf8 } from './encoding';
import { randomBytes } from './random';

const nonceSize = 12;

/**
 * Encrypts bytes for one place in the store. place names that place and is checked when opening, so
 * a value copied to another place does not open there. The result is nonce and ciphertext together.
 */
export async function lockBytes(key: CryptoKey, place: string, plain: Bytes): Promise<Bytes> {
    const iv = randomBytes(nonceSize);
    const sealed = await crypto.subtle.encrypt(
        { name: 'AES-GCM', iv, additionalData: utf8(place) },
        key,
        plain,
    );
    return concat(iv, new Uint8Array(sealed));
}

/** Reverses lockBytes. Throws 'damaged' if anything about the value or its place has changed. */
export async function openBytes(key: CryptoKey, place: string, box: Bytes): Promise<Bytes> {
    try {
        const plain = await crypto.subtle.decrypt(
            { name: 'AES-GCM', iv: box.subarray(0, nonceSize), additionalData: utf8(place) },
            key,
            box.subarray(nonceSize),
        );
        return new Uint8Array(plain);
    } catch (e) {
        throw new DeviceError('damaged', {}, e);
    }
}

export const lockJson = (key: CryptoKey, place: string, value: unknown): Promise<Bytes> =>
    lockBytes(key, place, utf8(JSON.stringify(value)));

export async function openJson<T>(key: CryptoKey, place: string, box: Bytes): Promise<T> {
    return JSON.parse(text(await openBytes(key, place, box))) as T;
}
