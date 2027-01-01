// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Whether this browser can open a form and seal the answers. */
export const opensForms = (): boolean =>
    'WebAssembly' in globalThis &&
    crypto.subtle !== undefined &&
    navigator.locks !== undefined &&
    'findLast' in Array.prototype &&
    looksBehind();

/** The form engine is full of such expressions. Safari before 16.4 does not even load it, so no form would open. */
function looksBehind(): boolean {
    try {
        return new RegExp('(?<=a)b').test('ab');
    } catch {
        return false;
    }
}
