// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { Decrypter, Encrypter, generateX25519Identity } from 'age-encryption';
import { beforeAll, expect, test, vi } from 'vitest';
import { keyFile, keyFileName, type KeyPair, makeKey, readKey, readRecipient } from '@/console/keyfile';
import { fingerprintOf } from '@/lib/fingerprint';

let key: KeyPair;
beforeAll(async () => {
    // Browsers say this about a page with https; Node says nothing.
    vi.stubGlobal('isSecureContext', true);
    key = await makeKey();
});

test('A fingerprint is the one of the contract', async () => {
    // The same example stands in server/internal/crypto/keys_test.go.
    expect(await fingerprintOf('age1pq1example')).toBe('rqmh rwxf 4msl pdvj bbn5');
});

test('A new key opens what was sealed to it, and its file gives it back', async () => {
    expect(key.recipient).toMatch(/^age1pq1/);
    const sealer = new Encrypter();
    sealer.addRecipient(key.recipient);
    const sealed = await sealer.encrypt('Rice, 40 kg');

    const file = keyFile(key, ['Key for the forms', 'Key holder: Selina Parvin']);
    expect(file.split('\n').slice(0, 2)).toEqual(['# Key for the forms', '# Key holder: Selina Parvin']);
    const back = await readKey(file.replaceAll('\n', '\r\n'));
    expect(back).toEqual(key);
    const opener = new Decrypter();
    opener.addIdentity(back.secret);
    expect(await opener.decrypt(sealed, 'text')).toBe('Rice, 40 kg');
});

test('A key can be typed from paper, in small letters and with gaps', async () => {
    const typed = key.secret.toLowerCase().replace(/.{6}/g, '$& ');
    expect((await readKey(`  ${typed}\n`)).recipient).toBe(key.recipient);
});

test('What is not a key is refused with the reason', async () => {
    const wrongLetter = key.secret.slice(0, -1) + (key.secret.endsWith('Q') ? 'P' : 'Q');
    for (const [text, code] of [
        ['Shopping list: rice, oil', 'none'],
        ['', 'none'],
        [key.recipient, 'public'],
        [`# public key: ${key.recipient}\n`, 'public'],
        [await generateX25519Identity(), 'old'],
        [key.secret.slice(0, -3), 'wrong'],
        [wrongLetter, 'wrong'],
    ] as const)
        await expect(readKey(text), text.slice(0, 30)).rejects.toMatchObject({ code });
});

test('The public part is found in a message, and a secret key in its place is refused', async () => {
    const lines = key.recipient.replace(/.{70}/g, '$&\n');
    const got = await readRecipient(`Here is my key:\n${lines}\nRahima`);
    expect(got).toEqual({ recipient: key.recipient, fingerprint: key.fingerprint });
    for (const [text, code] of [
        ['Here is my key', 'none'],
        [key.recipient.slice(0, -5), 'wrong'],
        [key.recipient.replace(/.$/, (c) => (c === 'q' ? 'p' : 'q')), 'wrong'],
        [key.secret, 'not_public'],
    ] as const)
        await expect(readRecipient(text), text.slice(0, 30)).rejects.toMatchObject({ code });
});

test('The name of a key file says whose key it is', () => {
    expect(keyFileName('Selina Parvin', 'k7qd 2m4x')).toBe('obhijatra-key-Selina-Parvin-k7qd.txt');
    expect(keyFileName(' রহিমা খাতুন ', 'k7qd 2m4x')).toBe('obhijatra-key-রহিমা-খাতুন-k7qd.txt');
    expect(keyFileName('../..', 'k7qd 2m4x')).toBe('obhijatra-key-holder-k7qd.txt');
});

test('Without https no key is made or read', async () => {
    vi.stubGlobal('isSecureContext', false);
    await expect(makeKey()).rejects.toMatchObject({ code: 'not_safe' });
    await expect(readKey(key.secret)).rejects.toMatchObject({ code: 'not_safe' });
    vi.stubGlobal('isSecureContext', true);
});
