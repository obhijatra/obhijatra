// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { readAddress } from '@/publicform/address';

const TOKEN = 'exjTkAR2eF5ZcmnZqg-oTw';

test('an address has a token, and what stands behind it', () => {
    expect(readAddress(`#${TOKEN}`)).toEqual({ token: TOKEN, language: '', prefill: {} });
    expect(
        readAddress(`#${TOKEN}?lang=bn&d[/data/owner]=Rahima+%26+sons&d[depth]=%E0%A7%AA%E0%A7%A6`),
    ).toEqual({
        token: TOKEN,
        language: 'bn',
        prefill: { '/data/owner': 'Rahima & sons', depth: '৪০' },
    });
    // As some mail programs write it, and with a question mark in a value.
    expect(readAddress(`#${TOKEN}?d[a]=1&amp;d[b]=who?`)?.prefill).toEqual({ a: '1', b: 'who?' });
});

test('what is no address is none', () => {
    for (const hash of ['', '#', `#${TOKEN.slice(1)}`, `#${TOKEN}x`, `#${TOKEN}/`, '#?lang=bn'])
        expect(readAddress(hash), hash).toBeNull();
});

test('first answers have limits, and names that are none are left out', () => {
    const many = Array.from({ length: 120 }, (_, i) => `d[q${i}]=${i}`).join('&');
    expect(Object.keys(readAddress(`#${TOKEN}?${many}`)!.prefill)).toHaveLength(100);
    expect(readAddress(`#${TOKEN}?d[a]=${'x'.repeat(10_001)}&d[]=1&d=2&e[b]=3`)!.prefill).toEqual({});
});
