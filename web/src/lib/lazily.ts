// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type AsyncComponentLoader, type Component, defineAsyncComponent } from 'vue';

/**
 * Fetches a part of the app, and twice more when it does not come. A browser now and then loses a request, even for a
 * file that it keeps for use without a connection, and the place on the screen would stay empty.
 */
export async function again<T>(fetch: () => Promise<T>): Promise<T> {
    for (const pause of [0, 500]) {
        try {
            return await fetch();
        } catch {
            await new Promise((over) => setTimeout(over, pause));
        }
    }
    return fetch();
}

/** A part of a page whose code is fetched when it is first shown. */
export const lazily = <T extends Component>(fetch: AsyncComponentLoader<T>): T =>
    defineAsyncComponent(() => again(fetch)) as T;
