// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** The state on screen, the one before it, and one that is being made. */
const KEPT = 3;

/**
 * Works something out once for each key and remembers it for the newest ones. A WeakMap alone would remember it for as
 * long as there is the key, and the steps of undo keep every sheet that there was. Whoever still holds an older answer
 * gets the same one again.
 */
export function newest<K extends WeakKey, V extends WeakKey>(work: (key: K) => V): (key: K) => V {
    let kept: { key: K; value: V }[] = [];
    const held = new WeakMap<K, WeakRef<V>>();
    return (key) => {
        const own = kept.find((x) => x.key === key);
        if (own) return own.value;
        const value = held.get(key)?.deref() ?? work(key);
        held.set(key, new WeakRef(value));
        kept = [{ key, value }, ...kept.slice(0, KEPT - 1)];
        return value;
    };
}
