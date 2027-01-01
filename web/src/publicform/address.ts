// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** What the address of a link says (contracts/public-v1.md, section 1). */
export interface Address {
    readonly token: string;
    readonly language: string;
    /** First answers, by the path of the question. */
    readonly prefill: Readonly<Record<string, string>>;
}

/** More than this many first answers, or a longer one, is a mistake of whoever wrote the address. */
const MOST = 100;
const LONGEST = 10_000;

/** Reads what stands after the # in the address. Null when there is no token in it. */
export function readAddress(hash: string): Address | null {
    const [token = '', ...rest] = hash.replace(/^#/, '').split('?');
    if (!/^[\w-]{22}$/.test(token)) return null;
    const prefill: Record<string, string> = {};
    let language = '';
    // Some programs that send mail write & as &amp; when they make a link.
    for (const [key, value] of new URLSearchParams(rest.join('?').replaceAll('&amp;', '&'))) {
        const path = /^d\[([^\]]+)\]$/.exec(key)?.[1];
        if (key === 'lang') language = value.trim();
        else if (path && value.length <= LONGEST && Object.keys(prefill).length < MOST) prefill[path] = value;
    }
    return { token, language, prefill };
}
