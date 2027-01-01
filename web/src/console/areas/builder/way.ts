// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * For a list of the browser: an arrow key takes what stands next in it, and with it everything on the way to what
 * somebody wants. So each step is made from where they set out, or what one on the way has no place for would be gone.
 * A change made anywhere else is a new place to set out from.
 */
export function wayThrough<T extends object>(): (now: T, make: (start: T) => T) => T {
    const starts = new WeakMap<T, T>();
    return (now, make) => {
        const start = starts.get(now) ?? now;
        const next = make(start);
        if (next !== start) starts.set(next, start);
        return next;
    };
}
