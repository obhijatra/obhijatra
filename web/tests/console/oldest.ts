// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Scripts that make a page believe that the browser is an old one. They run in the page, so each stands alone.

/** Takes away one thing that no form can be opened without. */
export const WITHOUT = {
    locks: () => Object.defineProperty(navigator, 'locks', { value: undefined }),
    findLast: () => Reflect.deleteProperty(Array.prototype, 'findLast'),
    lookBehind: () => {
        const make = (RegExp: RegExpConstructor, [what, how]: [string | RegExp, string?]) => {
            if (String(what).includes('(?<=')) throw new SyntaxError('invalid group specifier name');
            return new RegExp(what, how);
        };
        const apply = (RegExp: RegExpConstructor, _: unknown, how: [string]) => make(RegExp, how);
        window.RegExp = new Proxy(RegExp, { construct: make, apply });
    },
};

/** Takes away what at least one of the oldest browsers in docs/guides/browsers.md does not have. */
export function beOldest(): void {
    const steps = Object.getPrototypeOf(Object.getPrototypeOf([][Symbol.iterator]())) as object;
    const numbers = Object.getPrototypeOf(Uint8Array.prototype) as object;
    const helpers = 'map filter take drop flatMap reduce toArray forEach some every find';
    const missing: [object, string][] = [
        [Array, 'fromAsync'],
        [Array.prototype, 'toSorted toReversed toSpliced with'],
        [numbers, 'toSorted toReversed with'],
        [Uint8Array, 'fromHex fromBase64'],
        [Uint8Array.prototype, 'toHex toBase64'],
        [steps, helpers],
        [Object, 'groupBy'],
        [Map, 'groupBy'],
        [Set.prototype, 'union intersection difference symmetricDifference isSubsetOf isSupersetOf'],
        [Promise, 'withResolvers try'],
        [String.prototype, 'isWellFormed toWellFormed'],
        [Intl, 'Segmenter DurationFormat'],
        [URL, 'canParse parse'],
        [AbortSignal, 'any'],
        [Blob.prototype, 'bytes'],
        [Response.prototype, 'bytes'],
        [IDBFactory.prototype, 'databases'],
        [StorageManager.prototype, 'getDirectory'],
        [HTMLElement.prototype, 'showPopover hidePopover togglePopover'],
        [window, 'CompressionStream DecompressionStream OffscreenCanvas requestIdleCallback Iterator'],
    ];
    for (const [from, names] of missing)
        for (const name of names.split(' ')) Reflect.deleteProperty(from, name);
    window.Worker = class extends Worker {
        constructor(address: string | URL, options?: WorkerOptions) {
            if (options?.type === 'module') throw new TypeError('no modules in workers');
            super(address, options);
        }
    };
}
