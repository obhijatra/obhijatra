// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { isObject, isWholeText, parseStrictObject, wholeText } from './json';
import type { Digest } from './sealing';

// The document that is sealed as the content of a package (contracts/crypto-v1.md, section 3).

const format = 'obhijatra-content/1';
const anyType = 'application/octet-stream';
const mediaType = /^[a-z0-9][a-z0-9!#$&^_.+-]{0,63}\/[a-z0-9][a-z0-9!#$&^_.+-]{0,63}$/i;
const hash = /^[0-9a-f]{64}$/;

/** What opening.ts says when a file was sealed to other keys. From a worker only the text of an error comes. */
export const NOT_THIS_KEY = 'sealed to another key';

/** One attachment. Hash and size are those of the plain file. */
export interface ContentFile extends Digest {
    name: string;
    type: string;
    /** The hash of the sealed file, … */
    blob?: string;
    /** … or the instance of an earlier revision that brought the same file. */
    from?: string;
}

/**
 * Writes the document. The answers may hold half of a surrogate pair, which browsers let people
 * type and which is not text; the record would be refused for good because of it.
 */
export const writeContent = (instance: string, files: ContentFile[], client: object): string =>
    JSON.stringify({ format, instance: wholeText(instance), files, client });

/**
 * Reads the document as a server does. sealed holds the files of the manifest; without it only their
 * sizes are not checked. Null if it breaks a rule.
 */
export function readContent(
    source: string,
    sealed: Digest[] | null,
): { instance: string; files: ContentFile[] } | null {
    let v: Record<string, unknown>;
    try {
        v = parseStrictObject(source);
    } catch {
        return null;
    }
    const { instance, files } = v;
    if (v.format !== format || typeof instance !== 'string' || !instance || !Array.isArray(files))
        return null;
    const sizes = sealed && new Map(sealed.map((s) => [s.sha256, s.size]));
    const names = new Set<string>();
    const out: ContentFile[] = [];
    for (const f of files as unknown[]) {
        const file = readFile(f, sizes);
        if (!file || names.has(file.name.toLowerCase())) return null;
        names.add(file.name.toLowerCase());
        out.push(file);
    }
    return { instance, files: out };
}

function readFile(f: unknown, sizes: Map<string, number> | null): ContentFile | null {
    if (!isObject(f)) return null;
    const { name, type, size, sha256, blob, from } = f;
    if (typeof name !== 'string' || !isFileName(name) || typeof type !== 'string') return null;
    if (type !== '' && !mediaType.test(type)) return null;
    if (typeof sha256 !== 'string' || !hash.test(sha256)) return null;
    if (!Number.isSafeInteger(size) || (size as number) < 0) return null;
    const file = { name, type: type || anyType, size: size as number, sha256 };
    if (typeof from === 'string' && from !== '') return blob === undefined ? { ...file, from } : null;
    // Sealing always adds to a file.
    if (typeof blob !== 'string' || (sizes && file.size >= (sizes.get(blob) ?? 0))) return null;
    return { ...file, blob };
}

/** Names become part of paths when an office downloads files. */
export function isFileName(name: string): boolean {
    const length = [...name].length;
    if (length < 1 || length > 200 || name.startsWith('.') || !isWholeText(name)) return false;
    return !/[/\\\p{Cc}]/u.test(name);
}

/** What a browser says about a file's type, without parameters such as "codecs"; "" if it makes no sense. */
export function plainType(type: string): string {
    const bare = (type.split(';')[0] as string).trim().toLowerCase();
    return mediaType.test(bare) ? bare : '';
}
