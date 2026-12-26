// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

const encoder = new TextEncoder();
// fatal: broken text is an error, not a question mark. ignoreBOM keeps a leading mark, so that it is
// refused by whatever parses the text.
const decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

/** Bytes that own plain memory, as WebCrypto and IndexedDB want them. */
export type Bytes = Uint8Array<ArrayBuffer>;

export const utf8 = (text: string): Bytes => encoder.encode(text);

/** Throws on bytes that are not UTF-8. */
export const text = (bytes: Uint8Array): string => decoder.decode(bytes);

export function concat(...parts: Uint8Array[]): Bytes {
    const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
    let at = 0;
    for (const p of parts) {
        out.set(p, at);
        at += p.length;
    }
    return out;
}

export function hex(bytes: Uint8Array): string {
    let out = '';
    for (const b of bytes) out += b.toString(16).padStart(2, '0');
    return out;
}

/** base64url without padding. */
export function base64url(bytes: Uint8Array): string {
    let binary = '';
    // fromCharCode takes its bytes as arguments, and browsers limit how many there may be.
    for (let i = 0; i < bytes.length; i += 0x8000) {
        binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
    }
    return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** Reads strict base64url: no padding, no other characters, no stray bits. Null if it is not that. */
export function fromBase64url(s: string): Bytes | null {
    if (s.length % 4 === 1 || !/^[A-Za-z0-9_-]*$/.test(s)) return null;
    const binary = atob(s.replace(/-/g, '+').replace(/_/g, '/'));
    const out = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i);
    // Two texts must never stand for the same bytes, so the unused bits at the end must be zero.
    const tail = s.length % 4;
    if (tail !== 0 && base64url(out.subarray(out.length - (tail - 1))) !== s.slice(-tail)) return null;
    return out;
}
