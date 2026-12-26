// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowRef } from 'vue';
import { DeviceError, type EnrolmentLink, type FoundSite, isCode, readLink } from '@/device';
import { device } from './app';

// Joining a server takes several pages, and one tab does it at a time. Nothing of it is stored: the
// code in a link works once, and whoever closes the app before sending it still has the link.

/** The link this page was opened with, until the person has decided about it. */
export const offer = shallowRef<EnrolmentLink | null>(null);
/** The server that was asked who it is. */
export const found = shallowRef<FoundSite | null>(null);
/** The code was typed, so the person has to compare the server's fingerprint. */
export const mustCompare = shallowRef(false);

/** Takes the code out of the address, where it would stay in the browser's history. True if there was one. */
export function takeOffer(): boolean {
    if (!location.hash.startsWith('#e=')) return false;
    forgetJoining();
    try {
        offer.value = readLink(location.href);
    } catch {
        // Not a whole link. The page for joining says what else can be done.
    }
    history.replaceState(history.state, '', location.pathname + location.search);
    return true;
}

/** The app may talk only to the server it was opened from; its pages are not allowed to call others. */
export const isHere = (link: { url: string }): boolean => link.url === location.origin;

/** Asks the server of a link who it is. */
export async function ask(link: EnrolmentLink): Promise<void> {
    mustCompare.value = link.fingerprint === '';
    found.value = await device().findSite(link);
}

/** Forgets everything that was begun. */
export function forgetJoining(): void {
    offer.value = null;
    found.value = null;
}

/** What a scanned code says. Codes of other things are 'bad_link'. */
export function readScan(text: string): EnrolmentLink {
    try {
        return readLink(text);
    } catch (e) {
        throw isCode(e, 'bad_link') ? e : new DeviceError('bad_link');
    }
}
