// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { isOwnFault } from '../each';
import { DeviceError, isCode } from '../errors';
import { chunkSize, library } from '../vault/files';
import type { NeededFile } from '../vault/library';
import { ensureRoom } from '../vault/storage';
import type { Vault } from '../vault/vault';
import { type Conditions, allowed, cargoOf } from './allowed';
import type { Client } from './client';
import { type Pace, firstChunk, isDue, largestChunk, waitAfter } from './pace';

export interface DownloadContext {
    vault: Vault;
    client: Client;
    conditions(): Promise<Conditions>;
    pace: Pace;
    /** Files that were refused or arrived damaged, by hash, with the time to try them again. */
    troubled: Map<string, { failures: number; nextAt: number }>;
    /** Told whenever something new has been stored. */
    progress(): void;
    stopped(): boolean;
}

export interface DownloadOutcome {
    /** Files that are still missing. */
    missing: number;
    trickling: boolean;
    /** The server does not have a file any more. A pull will tell what took its place. */
    outdated: boolean;
    error?: DeviceError;
}

/**
 * Fetches the files that forms need, small ones first. A file is one download however many forms use
 * it, and goes on where it stopped.
 */
export async function download(c: DownloadContext): Promise<DownloadOutcome> {
    const wanted = await c.vault.library.missingFiles();
    const out: DownloadOutcome = { missing: wanted.length, trickling: false, outdated: false };
    const { env, files } = c.vault;
    for (const file of wanted) {
        const trouble = c.troubled.get(file.sha256);
        if (trouble && !isDue(trouble.nextAt, env.now())) continue;
        let further = false;
        const progress = () => {
            further = true;
            c.progress();
        };
        try {
            const end = await fetchFile({ ...c, progress }, file);
            if (end === 'done') out.missing--;
            else if (end === 'trickling') {
                out.trickling = true;
                break;
            } else break; // "no": larger files are not allowed either
        } catch (e) {
            // A file that the server will not give, that arrives damaged or that does not fit must not
            // hold up the others, nor the records that are still to be sent.
            if (!isOwnFault(e) && !isCode(e, 'refused', 'file_damaged', 'server_error')) throw e;
            out.error = e;
            // What is here of it cannot be gone on with.
            if (e.code === 'damaged') await files.remove([await files.idFor(file.sha256)]);
            // That more of it came does not count when all of it has to come again.
            const inARow = further && !isCode(e, 'damaged', 'file_damaged') ? 0 : trouble?.failures;
            const failures = (inARow ?? 0) + 1;
            if (e.facts.status === 404 && failures === 1) out.outdated = true;
            c.troubled.set(file.sha256, { failures, nextAt: env.now() + waitAfter(failures, env.random()) });
            // The server itself may be in trouble. The other files have their turn next time. When this one
            // does not fit, the others are larger.
            if (isCode(e, 'server_error', 'storage_full')) break;
        }
    }
    if (out.missing < wanted.length) c.vault.changed('forms');
    return out;
}

async function fetchFile(c: DownloadContext, file: NeededFile): Promise<'done' | 'trickling' | 'no'> {
    const { files } = c.vault;
    const id = await files.idFor(file.sha256);
    let have = 0;
    const row = await files.row(id);
    if (row && row.size === file.size) have = row.have;
    else {
        await ensureRoom(file.size);
        await files.begin(id, library, file, file.size);
        if (file.size === 0) await files.append(id, new Uint8Array(0));
    }
    while (have < file.size) {
        const rule = allowed(cargoOf(file.size), await c.conditions());
        if (rule === 'no' || c.stopped()) return 'no';
        if (rule === 'trickle') {
            const now = c.vault.env.now();
            if (c.pace.trickleAt > now) return 'trickling';
            c.pace.trickle('down', now);
        }
        const chunk = Math.min(c.pace.chunk, rule === 'trickle' ? firstChunk : largestChunk);
        const length = Math.min(file.size - have, chunk);
        have = await fetchPart(c, id, file, have, length);
        if (rule === 'trickle' && have < file.size) return 'trickling';
    }
    if (await files.accept(id, file.sha256)) return 'done';
    throw new DeviceError('file_damaged');
}

/** Fetches some bytes and stores what arrives, even if the connection breaks half-way. */
async function fetchPart(
    c: DownloadContext,
    id: string,
    file: NeededFile,
    from: number,
    length: number,
): Promise<number> {
    const under = c.pace.begin(length);
    const headers = { Range: `bytes=${from}-${from + length - 1}` };
    const path = `/osp/v1/blobs/${file.sha256}`;
    const answer = await c.client.send({ method: 'GET', path, headers }).catch((e: unknown) => {
        under.failed(e);
        throw e;
    });
    // A server or proxy may ignore the range and send the file from its beginning.
    let skip = answer.status === 206 ? 0 : from;
    let have = from;
    let waiting: Uint8Array[] = [];
    let size = 0;
    const store = async () => {
        const all = new Uint8Array(size);
        let at = 0;
        for (const p of waiting) {
            all.set(p, at);
            at += p.length;
        }
        waiting = [];
        size = 0;
        if (all.length === 0) return;
        have = await c.vault.files.append(id, all);
        c.progress();
    };
    try {
        for await (const piece of answer.pieces()) {
            const useful = piece.subarray(Math.min(skip, piece.length));
            skip -= piece.length - useful.length;
            const room = file.size - have - size;
            waiting.push(useful.subarray(0, room));
            size += Math.min(useful.length, room);
            if (size >= chunkSize) await store();
            if (have + size === file.size) break;
        }
        under.passed();
    } catch (e) {
        under.failed(e);
        await store();
        throw e;
    }
    await store();
    if (have === from) throw new DeviceError('refused', { status: answer.status });
    return have;
}
