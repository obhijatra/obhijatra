// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

const PART = 1 << 20;

async function same(a: File, b: File): Promise<boolean> {
    if (a.name !== b.name || a.size !== b.size) return false;
    // Part by part: a list can have 200 MB, and a small computer not much more memory than that.
    for (let at = 0; at < a.size; at += PART) {
        const [x, y] = await Promise.all(
            [a, b].map(async (f) => new Uint8Array(await f.slice(at, at + PART).arrayBuffer())),
        );
        if (x!.some((byte, i) => byte !== y![i])) return false;
    }
    return true;
}

/**
 * Whether somebody has chosen the same files again. The browser makes new ones of them each time, and one that
 * was changed on the disk since cannot be read any more: then it is another one.
 */
export async function sameFiles(a: readonly File[], b: readonly File[]): Promise<boolean> {
    if (a.length !== b.length) return false;
    try {
        for (const [i, x] of a.entries()) if (x !== b[i] && !(await same(x, b[i]!))) return false;
        return true;
    } catch {
        return false;
    }
}
