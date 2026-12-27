// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Component } from 'vue';

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

/**
 * Fetches a part of the page that comes after the first. When the connection breaks just then, it is tried
 * again; at last the whole page is loaded once more, because some browsers never ask twice for the same file,
 * and because a server that has been updated has other files now.
 */
export async function fetched<T extends Component>(part: () => Promise<{ default: T }>): Promise<T> {
    for (let i = 1; i <= 3; i++) {
        try {
            return (await part()).default;
        } catch {
            await wait(1_000 * 2 ** i);
        }
    }
    if (!navigator.onLine) await new Promise((r) => addEventListener('online', r, { once: true }));
    location.reload();
    return new Promise<never>(() => {});
}
