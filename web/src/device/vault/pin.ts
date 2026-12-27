// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type StretchCost, stretchPin } from '../crypto/background';
import { concat, utf8 } from '../crypto/encoding';
import { randomBytes } from '../crypto/random';
import { DeviceError } from '../errors';
import type { Database } from './database';
import type { PersonRow, RegistrySchema, Wrapping } from './schema';

// How a PIN opens the store (contracts/crypto-v1.md, section 4):
//
//   secret = Argon2id(PIN, salt)
//   factor = HMAC(key that the browser will not export, secret)
//   data key is wrapped with HKDF(secret | factor, salt)
//
// Neither the PIN alone nor a copy of the browser's data without the browser's key opens anything.

/** Never weaker than this; see chooseCost. */
const leastCost: StretchCost = { memory: 19_456, passes: 2, lanes: 1 };
const mostPasses = 10;
const wantedMs = 500;

export const mostWrongPins = 10;

const second = 1000;
const minute = 60 * second;
/** How long to wait after the first, second, … wrong PIN in a row. */
const waits = [0, 0, 0, 30 * second, minute, 5 * minute, 15 * minute, 30 * minute, 60 * minute];

/** Reads a PIN as typed: Bangla digits and full-width digits count as the same digits. */
export function normalisePin(pin: string): string {
    return pin
        .normalize('NFKC')
        .trim()
        .replace(/[\u09e6-\u09ef]/g, (d) => String(d.charCodeAt(0) - 0x09e6));
}

/** Says what is wrong with a new PIN, or null. */
export function pinProblem(pin: string, least: number): 'pin_too_short' | 'pin_too_simple' | null {
    const chars = [...normalisePin(pin)].map((c) => c.codePointAt(0) as number);
    if (chars.length < least) return 'pin_too_short';
    const steps = new Set(chars.slice(1).map((c, i) => c - (chars[i] as number)));
    const step = [...steps][0] as number;
    // 111111, 123456, 987654
    return steps.size === 1 && Math.abs(step) <= 1 ? 'pin_too_simple' : null;
}

/** Chooses how slow the PIN check is: about half a second on this device, and never below the floor. */
export async function chooseCost(): Promise<StretchCost> {
    const start = performance.now();
    await stretchPin('000000', randomBytes(16), leastCost);
    const ms = Math.max(1, performance.now() - start);
    const passes = Math.floor((leastCost.passes * wantedMs) / ms);
    return { ...leastCost, passes: Math.min(mostPasses, Math.max(leastCost.passes, passes)) };
}

export const newFactor = (): Promise<CryptoKey> =>
    crypto.subtle.generateKey({ name: 'HMAC', hash: 'SHA-256', length: 256 }, false, ['sign']);

export const newDataKey = (): Promise<CryptoKey> =>
    crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, true, ['encrypt', 'decrypt']);

const wrappedFor = (person: string) => `obhijatra-vault/1|${person}|data-key`;

export async function wrapDataKey(
    key: CryptoKey,
    person: string,
    pin: string,
    factor: CryptoKey,
    cost: StretchCost,
): Promise<Wrapping> {
    const salt = randomBytes(16);
    const iv = randomBytes(12);
    const wrapped = await crypto.subtle.wrapKey('raw', key, await wrappingKey(pin, salt, factor, cost), {
        name: 'AES-GCM',
        iv,
        additionalData: utf8(wrappedFor(person)),
    });
    return { v: 1, salt, cost, box: concat(iv, new Uint8Array(wrapped)) };
}

/** Returns null when the PIN is wrong. The key can be exported only if asked, to wrap it again. */
async function unwrapDataKey(
    row: { id: string; factor: CryptoKey; wrapping: Wrapping },
    pin: string,
    exportable: boolean,
): Promise<CryptoKey | null> {
    const { salt, cost, box } = row.wrapping;
    const kek = await wrappingKey(pin, salt, row.factor, cost);
    try {
        return await crypto.subtle.unwrapKey(
            'raw',
            box.subarray(12),
            kek,
            { name: 'AES-GCM', iv: box.subarray(0, 12), additionalData: utf8(wrappedFor(row.id)) },
            { name: 'AES-GCM' },
            exportable,
            ['encrypt', 'decrypt'],
        );
    } catch {
        return null;
    }
}

async function wrappingKey(pin: string, salt: Wrapping['salt'], factor: CryptoKey, cost: StretchCost) {
    const secret = await stretchPin(normalisePin(pin), salt, cost);
    const second = new Uint8Array(await crypto.subtle.sign('HMAC', factor, secret));
    const both = await crypto.subtle.importKey('raw', concat(secret, second), 'HKDF', false, ['deriveKey']);
    return crypto.subtle.deriveKey(
        { name: 'HKDF', hash: 'SHA-256', salt, info: utf8('obhijatra/vault/v1') },
        both,
        { name: 'AES-GCM', length: 256 },
        false,
        ['wrapKey', 'unwrapKey'],
    );
}

/**
 * Tries a PIN. The try is counted before the PIN is checked, so closing the tab at the right moment
 * does not give a free guess. A try in which the device could not work out the PIN at all, for example
 * for want of memory, is taken back: it says nothing about the PIN, and ten of them would lock the store.
 */
export async function tryPin(
    registry: Database<RegistrySchema>,
    person: string,
    pin: string,
    now: number,
    exportable = false,
): Promise<CryptoKey> {
    const { row, before } = await countTry(registry, person, now);
    if (!row.factor || !row.wrapping) throw new DeviceError('not_found');
    const wrapped = { id: row.id, factor: row.factor, wrapping: row.wrapping };
    const key = await unwrapDataKey(wrapped, pin, exportable).catch(async (error) => {
        await takeBack(registry, row, before).catch(() => {});
        throw error;
    });
    if (!key) {
        const triesLeft = mostWrongPins - row.wrongPins;
        if (triesLeft === 0) throw new DeviceError('pin_locked');
        throw new DeviceError('wrong_pin', { triesLeft, waitMs: waitLeft(row, now) });
    }
    await registry.write(['people'], async (tx) => {
        const row = await tx.objectStore('people').get(person);
        if (!row) return;
        await tx.objectStore('people').put({ ...row, wrongPins: 0, lastWrongAt: 0, pinRun: row.pinRun + 1 });
    });
    return key;
}

/** Counts a try. before is when the last one was. */
async function countTry(
    registry: Database<RegistrySchema>,
    person: string,
    now: number,
): Promise<{ row: PersonRow; before: number }> {
    const { row, before, waitMs } = await registry.write(['people'], async (tx) => {
        const row = await tx.objectStore('people').get(person);
        if (!row) throw new DeviceError('not_found');
        if (row.wrongPins >= mostWrongPins) throw new DeviceError('pin_locked');
        const waitMs = waitLeft(row, now);
        const before = row.lastWrongAt;
        if (waitMs === 0) row.wrongPins++;
        // While waiting the time stays as it is, unless the clock was moved back: then the wait starts
        // again from now, instead of lasting until the clock catches up.
        if (waitMs === 0 || now < row.lastWrongAt) row.lastWrongAt = now;
        await tx.objectStore('people').put(row);
        return { row, before, waitMs };
    });
    if (waitMs > 0) throw new DeviceError('pin_wait', { waitMs });
    return { row, before };
}

/**
 * Takes back a try that came to nothing. Another tab may have tried since: its try stays counted, and so does its
 * time. If it had the right PIN, the count has begun afresh and this try is not in it any more.
 */
async function takeBack(registry: Database<RegistrySchema>, mine: PersonRow, before: number) {
    await registry.write(['people'], async (tx) => {
        const row = await tx.objectStore('people').get(mine.id);
        if (!row || row.pinRun !== mine.pinRun) return;
        const lastWrongAt = row.lastWrongAt === mine.lastWrongAt ? before : row.lastWrongAt;
        await tx.objectStore('people').put({ ...row, wrongPins: row.wrongPins - 1, lastWrongAt });
    });
}

/** Milliseconds until the next try is allowed. */
export function waitLeft(row: Pick<PersonRow, 'wrongPins' | 'lastWrongAt'>, now: number): number {
    const wait = waits[Math.min(row.wrongPins, waits.length) - 1] ?? 0;
    return Math.min(wait, Math.max(0, row.lastWrongAt + wait - now));
}
