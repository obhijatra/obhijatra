// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type DeviceError, isCode } from './errors';

/**
 * True for a fault of one thing: it cannot be read here any more, or there is no room for it. That says
 * nothing about the things next to it.
 */
export const isOwnFault = (e: unknown): e is DeviceError =>
    isCode(e, 'damaged', 'storage_unavailable', 'storage_full');

/**
 * Does the same with one thing after the other. One that has a fault of its own does not keep the
 * others from their turn. Returns the first such fault, for whoever has to report it.
 */
export async function each<T>(
    all: Iterable<T>,
    work: (one: T) => Promise<unknown>,
): Promise<DeviceError | undefined> {
    let fault: DeviceError | undefined;
    for (const one of all) {
        try {
            await work(one);
        } catch (e) {
            if (!isOwnFault(e)) throw e;
            fault ??= e;
        }
    }
    return fault;
}

/** What has been read, or null if it is damaged. */
export async function unlessDamaged<T>(reading: Promise<T>): Promise<T | null> {
    try {
        return await reading;
    } catch (e) {
        if (!isCode(e, 'damaged')) throw e;
        return null;
    }
}
