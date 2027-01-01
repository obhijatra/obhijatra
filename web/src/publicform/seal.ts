// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { openSealer, type Sealer } from '@/device/crypto/background';
import { type ContentFile, isFileName, plainType, writeContent } from '@/device/crypto/content';
import { base64url, type Bytes, concat, utf8 } from '@/device/crypto/encoding';
import type { Finished } from '@/engine/types';
import { withInstanceId } from '@/engine/xml';
import { Refusal, type Opening } from './server';

/** The largest content that the server takes, before it is written as text (contracts/public-v1.md, section 5). */
const MAX_CONTENT = 6 << 20;
/** What the seal and the addresses of the recipients add to a file, generously. */
const FOR_THE_SEAL = 64 << 10;
const PIECE = 1 << 20;

/** Fetches all that sealing needs: for a worker, and for this page where a worker cannot start. */
export async function getReady(): Promise<void> {
    (await openSealer([])).close();
    await import('@/device/crypto/sealing');
}

/**
 * A form may make the ID of a record from an answer, such as a name. By a link the record gets a random one all the
 * same: a stranger must neither take an ID before the person who has it, nor find out which ones are there. It is made
 * of the ID of the draft, so that answers which are sent once more from there stay one record.
 */
export function underRandomId(record: Finished, draft: string): Finished {
    if (/^uuid:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(record.instanceId)) return record;
    const instanceId = `uuid:${draft}`;
    return { ...record, instanceId, xml: withInstanceId(record.xml, instanceId) };
}

export interface SealedFile {
    readonly sha256: string;
    readonly bytes: Bytes;
}

/**
 * Seals a finished record as a device does (contracts/crypto-v1.md, section 3), to everybody who may read it. Each
 * file is handed to `keep` as soon as it is ready, so that no more than one is in memory. Gives the content.
 */
export async function sealRecord(
    record: Finished,
    { seal: to, limits }: Pick<Opening, 'seal' | 'limits'>,
    language: string,
    keep: (file: SealedFile) => Promise<void>,
): Promise<string> {
    // The server would refuse it for good. While it is still a draft the person can take a smaller photo.
    const sizes = record.files.map((f) => f.size);
    if (sizes.some((n) => n > limits.file) || sizes.reduce((a, b) => a + b, 0) > limits.record)
        throw new Refusal('too_large', 413);
    const sealer = await openSealer([...to!.recipients]);
    try {
        const listed: ContentFile[] = [];
        for (const f of record.files) {
            if (!isFileName(f.name)) throw new Refusal('record_invalid', 422);
            const { plain, sealed, bytes } = await sealBlob(sealer, await f.blob());
            await keep({ sha256: sealed.sha256, bytes });
            listed.push({ name: f.name, type: plainType(f.type), ...plain, blob: sealed.sha256 });
        }
        // Nothing about the phone or the computer goes along.
        const content = utf8(writeContent(record.xml, listed, { app: 'web', language }));
        if (content.length > MAX_CONTENT - FOR_THE_SEAL) throw new Refusal('too_large', 413);
        return base64url((await sealBlob(sealer, new Blob([content]))).bytes);
    } finally {
        sealer.close();
    }
}

async function sealBlob(sealer: Sealer, blob: Blob) {
    const pieces: Bytes[] = [];
    let at = 0;
    const read = async () => {
        if (at >= blob.size) return null;
        const piece = new Uint8Array(await blob.slice(at, at + PIECE).arrayBuffer());
        at += piece.length;
        return piece;
    };
    const done = await sealer.seal(read, async (piece) => void pieces.push(piece));
    return { ...done, bytes: pieces.length === 1 ? pieces[0]! : concat(...pieces) };
}
