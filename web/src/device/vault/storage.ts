// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { DeviceError } from '../errors';

export interface StorageState {
    /** The browser has promised to keep the data. Undefined where it does not say. */
    persisted: boolean | undefined;
    /** Opened from the home screen or as an installed app. */
    installed: boolean;
    /**
     * - safe: persisted, or an installed app on an iPhone or iPad;
     * - may_be_cleared: the browser may delete everything when the device runs out of space;
     * - seven_days: Safari in a tab deletes everything after seven days without a visit.
     */
    risk: 'safe' | 'may_be_cleared' | 'seven_days';
    /** Bytes that can still be stored, as far as the browser tells. */
    free: number | undefined;
    used: number | undefined;
}

export async function storageState(): Promise<StorageState> {
    const persisted = await manager()
        ?.persisted?.()
        .catch(() => undefined);
    const { free, used } = await space();
    const installed =
        (navigator as Navigator & { standalone?: boolean }).standalone === true ||
        globalThis.matchMedia?.('(display-mode: standalone)').matches === true;
    const safari = isSafari();
    let risk: StorageState['risk'] = 'may_be_cleared';
    if (persisted || (installed && safari)) risk = 'safe';
    else if (safari) risk = 'seven_days';
    return { persisted, installed, risk, free, used };
}

/**
 * Asks the browser to keep the data. Firefox asks the person, so call this after they pressed
 * something, and do not wait for it: without an answer it never resolves.
 */
export async function keepStorage(): Promise<boolean> {
    try {
        return (await manager()?.persist?.()) ?? false;
    } catch {
        return false;
    }
}

/**
 * Files leave this much, so that answers can still be saved, and records be sent, which is what frees
 * room.
 */
const forAnswers = 20 * (1 << 20);
/** What is sealed to be sent, and news from the server, leave this much for what the app has to note. */
export const forNotes = forAnswers / 2;

/**
 * Fails early when something will not fit, instead of filling the disk first. Answers are not asked
 * about: they are always tried, because the browser's numbers are rough.
 */
export async function ensureRoom(bytes: number, leave = forAnswers): Promise<void> {
    const { free } = await space();
    if (free !== undefined && bytes > 0 && bytes + leave > free) throw new DeviceError('storage_full');
}

function manager(): Partial<StorageManager> | undefined {
    return (globalThis.navigator as Navigator | undefined)?.storage;
}

async function space(): Promise<{ free?: number; used?: number }> {
    try {
        // Not in Safari before 17.
        const e = await manager()?.estimate?.();
        if (e?.quota === undefined || e.usage === undefined) return {};
        return { free: Math.max(0, e.quota - e.usage), used: e.usage };
    } catch {
        return {};
    }
}

/** Every browser on iPhone and iPad is Safari inside and follows its storage rules. */
function isSafari(): boolean {
    const agent = navigator.userAgent;
    const mobile =
        /iPhone|iPad|iPod/.test(agent) || (/Macintosh/.test(agent) && navigator.maxTouchPoints > 1);
    return mobile || (/Safari\//.test(agent) && !/Chrome|Chromium|Android/.test(agent));
}
