// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowRef } from 'vue';

export interface Snack {
    text: string;
    /** One thing the person can do about it, nearly always "Undo". */
    action?: { label: string; run: () => void } | undefined;
}

/** The message on screen now; <PageOverlays> draws it. */
export const snack = shallowRef<(Snack & { id: number }) | null>(null);

let count = 0;

/**
 * Says for a moment that something was done. A newer message takes the place of the one before it.
 * Not for errors: they must stay until they are read, in a Banner or beside the field.
 */
export function showSnack(text: string, action?: Snack['action']): void {
    snack.value = { id: ++count, text, ...(action && { action }) };
}

export function closeSnack(): void {
    snack.value = null;
}
