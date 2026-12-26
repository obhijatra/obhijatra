// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { FormError } from './errors';
import type { SessionFile } from './types';

const EXTENSIONS: Record<string, string> = {
    'image/jpeg': 'jpg',
    'image/png': 'png',
    'image/webp': 'webp',
    'image/gif': 'gif',
    'image/heic': 'heic',
    'image/avif': 'avif',
    'image/svg+xml': 'svg',
    'audio/mpeg': 'mp3',
    'audio/mp4': 'm4a',
    'audio/ogg': 'ogg',
    'audio/wav': 'wav',
    'audio/webm': 'weba',
    'audio/aac': 'aac',
    'video/mp4': 'mp4',
    'video/webm': 'webm',
    'video/quicktime': 'mov',
    'video/3gpp': '3gp',
    'application/pdf': 'pdf',
    'text/csv': 'csv',
    'text/plain': 'txt',
};
const TYPES = new Map(Object.entries(EXTENSIONS).map(([type, extension]) => [extension, type]));

function extensionOf(file: Blob): string {
    const type = file.type.split(';')[0]?.trim().toLowerCase() ?? '';
    const known = EXTENSIONS[type];
    if (known) return known;
    const given =
        file instanceof File ? /\.([a-z0-9]{1,8})$/i.exec(file.name)?.[1]?.toLowerCase() : undefined;
    return given ?? 'bin';
}

function typeOf(name: string): string {
    return TYPES.get(name.slice(name.lastIndexOf('.') + 1).toLowerCase()) ?? 'application/octet-stream';
}

/** The contract's rule for file names in a record: contracts/crypto-v1.md, section 3. */
function isSafeName(name: string): boolean {
    // oxlint-disable-next-line no-control-regex
    return name.length >= 1 && name.length <= 200 && !/^\.|[/\\\u0000-\u001F\u007F-\u009F]/.test(name);
}

/** The files of one record. Names are made here: a camera's own names can repeat, and can tell too much. */
export class FileStore {
    /** By lower-case name, because two names may not differ by case alone. */
    private readonly files = new Map<string, SessionFile>();

    constructor(
        restored: readonly SessionFile[],
        private readonly now: () => number,
    ) {
        for (const file of restored) this.files.set(file.name.toLowerCase(), file);
    }

    add(blob: Blob, name = this.newName(extensionOf(blob))): SessionFile {
        if (!isSafeName(name))
            throw new FormError('answer_invalid', { field: name, reason: 'the file name is not safe' });
        const file: SessionFile = {
            name,
            type: blob.type || typeOf(name),
            size: blob.size,
            blob: () => Promise.resolve(blob),
        };
        this.files.set(name.toLowerCase(), file);
        return file;
    }

    get(name: string): SessionFile | null {
        return this.files.get(name.toLowerCase()) ?? null;
    }

    private newName(extension: string): string {
        for (;;) {
            const [random = 0] = crypto.getRandomValues(new Uint32Array(1));
            const name = `${this.now()}-${random.toString(36)}.${extension}`;
            if (!this.files.has(name)) return name;
        }
    }
}

/** A file the record names but the device does not have, or one that is part of the form. */
export function fileElsewhere(name: string, blob: () => Promise<Blob>): SessionFile {
    return { name, type: typeOf(name), size: 0, blob };
}
