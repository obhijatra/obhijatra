// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { fingerprintOf } from '@/lib/fingerprint';

// Keys for end-to-end encrypted forms. The secret part opens the answers. It is made in the browser,
// goes into a file and onto paper, and is never sent anywhere; the server only gets the public part.
//
// The file is one that the free tool "age" also reads: age --decrypt --identity <file>.

export interface KeyPair {
    /** Opens what was sealed to the recipient: "AGE-SECRET-KEY-PQ-1…". */
    secret: string;
    /** The public part: "age1pq1…". */
    recipient: string;
    fingerprint: string;
}

/** Why a text is not a key. The code names the wording: key_<code>. */
export class KeyError extends Error {
    override readonly name = 'KeyError';

    constructor(readonly code: 'none' | 'public' | 'old' | 'wrong' | 'not_public' | 'not_safe') {
        super(code);
    }
}

/** On a page without https somebody on the way could read along, and browsers refuse to help. */
function safe(): void {
    if (!isSecureContext) throw new KeyError('not_safe');
}

const pairOf = async (secret: string): Promise<KeyPair> => {
    const { identityToRecipient } = await import('age-encryption');
    const recipient = await identityToRecipient(secret);
    return { secret, recipient, fingerprint: await fingerprintOf(recipient) };
};

export async function makeKey(): Promise<KeyPair> {
    safe();
    const { generateHybridIdentity } = await import('age-encryption');
    return pairOf(await generateHybridIdentity());
}

/** The lines that count: in a key file those with a # only explain it. */
const plain = (text: string): string =>
    text
        .split(/\r?\n/)
        .filter((line) => !line.trimStart().startsWith('#'))
        .join('')
        .replace(/\s+/g, '');

/** Reads a key file, or the key as it was typed or pasted from the recovery page. */
export async function readKey(text: string): Promise<KeyPair> {
    safe();
    const typed = plain(text);
    const secret = /AGE-SECRET-KEY-PQ-1[A-Z0-9]{58}/.exec(typed.toUpperCase())?.[0];
    if (!secret) {
        if (/AGE-SECRET-KEY-PQ-/i.test(typed)) throw new KeyError('wrong');
        if (/AGE-SECRET-KEY-1/i.test(typed)) throw new KeyError('old');
        throw new KeyError(/age1pq1/i.test(typed || text) ? 'public' : 'none');
    }
    try {
        return await pairOf(secret);
    } catch {
        // The key ends with a check that notices nearly every wrong letter.
        throw new KeyError('wrong');
    }
}

/** Reads a public key that somebody sent, with or without the words around it. */
export async function readRecipient(text: string): Promise<{ recipient: string; fingerprint: string }> {
    safe();
    if (/AGE-SECRET-KEY-/i.test(text)) throw new KeyError('not_public');
    // Mail programs break the long line, and the next word after it may follow at once.
    const recipient = /age1pq1[a-z0-9]{1952}/.exec(text.replace(/\s+/g, ''))?.[0];
    if (!recipient) throw new KeyError(/age1pq1/.test(text) ? 'wrong' : 'none');
    const { Encrypter } = await import('age-encryption');
    try {
        new Encrypter().addRecipient(recipient);
    } catch {
        throw new KeyError('wrong');
    }
    return { recipient, fingerprint: await fingerprintOf(recipient) };
}

/** What a key file says above the key: each line explains it to a person. */
export const keyFile = (key: KeyPair, about: readonly string[]): string =>
    [...about.map((line) => `# ${line}`), `# public key: ${key.recipient}`, key.secret, ''].join('\n');

/** A name for the file that says whose key it is, in letters that every system takes. */
export function keyFileName(holder: string, fingerprint: string): string {
    const name = holder
        .normalize('NFC')
        .trim()
        .replace(/[^\p{L}\p{M}\p{N}]+/gu, '-')
        .replace(/^-+|-+$/g, '');
    return `obhijatra-key-${name || 'holder'}-${fingerprint.slice(0, 4)}.txt`;
}
