// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

/**
 * Fetches something that the page needs before it can go on. When the connection breaks just then, it is tried
 * again; at last the whole page is loaded once more, because some browsers never ask twice for the same file,
 * and because a server that has been updated has other files now.
 */
export async function patiently<T>(work: () => Promise<T>): Promise<T> {
    for (let i = 1; i <= 3; i++) {
        try {
            return await work();
        } catch {
            await wait(1_000 * 2 ** i);
        }
    }
    if (!navigator.onLine) await new Promise((r) => addEventListener('online', r, { once: true }));
    location.reload();
    return new Promise<never>(() => {});
}

/** The same for a part of the page. */
export const fetched = async <T>(part: () => Promise<{ default: T }>): Promise<T> =>
    (await patiently(part)).default;
