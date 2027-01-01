// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Bytes, base64url } from '../crypto/encoding';
import { isOwnFault } from '../each';
import { DeviceError, ifRoom, isCode } from '../errors';
import type { PackageRow, Part } from '../vault/schema';
import type { Vault } from '../vault/vault';
import { type Conditions, allowed, cargoOf } from './allowed';
import { type Client, jsonBody } from './client';
import { type PackageResult, readResults } from './messages';
import { type Pace, firstChunk, isDue, largestChunk, waitAfter } from './pace';
import { readSealed } from './pack';
import { believeReceipt } from './proof';
import { settlePackage, settleStores, unreadable } from './settle';

/** Limits of contracts/osp-v1.md, section 5. */
const mostPackages = 50;
const largestRequest = 2 * (1 << 20);
const largestInline = 512 << 10;
/** Room for the names and brackets around packages in a request. */
const perPackage = 64;
/** For so long nobody asks again about a package of which only files are missing. */
const knownForMs = 3_600_000;
/** So often storage may fail to answer before its bytes count as lost. */
const mostReads = 3;

export interface PushContext {
    vault: Vault;
    client: Client;
    conditions(): Promise<Conditions>;
    pace: Pace;
    /** Packages that have failed since the person pressed "Send now". That ended the waits from before, not theirs. */
    failed: Set<string>;
    /** Told which packages are on their way now. */
    sending(packages: string[]): void;
    /** Told whenever the server has more of the records than before. */
    progress(): void;
    stopped(): boolean;
}

/** What is left to do after one run over the outbox. */
export interface PushOutcome {
    /** Records for which a receipt came: sent, or refused for good. */
    settled: number;
    /** A large file is waiting for its next small piece. */
    trickling: boolean;
    /** Corrections may go now that the records they correct have arrived. */
    unblocked: boolean;
    /** The newest fault that concerned one package only. */
    error?: DeviceError;
}

/** One run over the outbox. Everything here works while the store is locked. */
export class Push {
    private settled = 0;
    private trickling = false;
    private error: DeviceError | undefined;
    /** Packages that the server knows and that lack something, in order. */
    private readonly open = new Map<string, PackageRow>();
    private readonly announced = new Set<string>();

    constructor(private readonly c: PushContext) {}

    /** Sends the answers themselves. They all go before any file. */
    async contents(): Promise<void> {
        let before: number;
        do {
            // A correction may go only after the record it corrects, so go round again after a success.
            before = this.settled;
            await this.announce();
        } while (this.settled > before && !this.c.stopped());
    }

    /** Sends the files of one kind of the packages that contents() has announced. */
    files(kind: 'small_file' | 'large_file'): Promise<void> {
        return this.parts((i, part) => i > 0 && cargoOf(part.size) === kind);
    }

    async outcome(): Promise<PushOutcome> {
        const unblocked = this.settled > 0 && (await this.due()).some((p) => !this.announced.has(p.id));
        return {
            settled: this.settled,
            trickling: this.trickling,
            unblocked,
            ...(this.error && { error: this.error }),
        };
    }

    /** Packages whose turn it is, in the order in which they were made. */
    private async due(): Promise<PackageRow[]> {
        const rows = await this.c.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll());
        const waiting = new Set(rows.filter((p) => p.state === 'waiting').map((p) => p.instance));
        const { manual } = await this.c.conditions();
        const now = this.c.vault.env.now();
        const waits = (p: PackageRow) => !isDue(p.nextAt, now) && (!manual || this.c.failed.has(p.id));
        return (
            rows
                .filter((p) => p.state === 'waiting' && (manual || p.auto) && !waits(p))
                .filter((p) => !p.replaces || !waiting.has(p.replaces)) // a correction follows what it corrects
                // One that keeps failing must not stand in the way of the others.
                .sort((a, b) => a.attempts - b.attempts || a.seq - b.seq)
        );
    }

    // ---- Manifests, with contents that are small enough ----

    /**
     * Tells the server about the packages, learns what it still needs of each, and sends contents that
     * were too large to go with the manifest. Batch by batch, so that a fault which ends this run does
     * not take back what went well before it.
     */
    private async announce(): Promise<void> {
        this.open.clear();
        const { manual } = await this.c.conditions();
        const queue: PackageRow[] = [];
        for (const p of await this.due()) {
            const isKnown = manual ? this.announced.has(p.id) : this.wasToldLately(p);
            if (!lacksOnlyFiles(p) || !isKnown) queue.push(p);
            else {
                this.open.set(p.id, p);
                this.announced.add(p.id);
            }
        }
        const mayGo = async () => allowed('data', await this.c.conditions()) !== 'no';
        while (queue.length > 0 && !this.c.stopped() && (await mayGo())) {
            const batch: PackageRow[] = [];
            const entries: { manifest: string; content?: string }[] = [];
            // One request should not take longer than one chunk.
            const most = Math.min(largestRequest, this.c.pace.chunk);
            let size = 0;
            while (queue[0] && batch.length < mostPackages) {
                const entry = await this.entry(queue[0]);
                if (!entry) {
                    queue.shift();
                    continue;
                }
                const more = entry.manifest.length + (entry.content?.length ?? 0) + perPackage;
                const alone = queue[0].alone || batch[0]?.alone;
                if (batch.length > 0 && (alone || size + more > most)) break;
                size += more;
                entries.push(entry);
                this.announced.add(queue[0].id);
                batch.push(queue.shift() as PackageRow);
            }
            if (batch.length === 0) continue;
            await this.post(batch, entries);
            await this.parts((i) => i === 0);
        }
    }

    /**
     * The server has said not long ago what it lacks of this one. Its files go on from there. To tell of all
     * that wait for a better network with every new record would be more than a slow line can carry. Should the
     * server know something else by now, it says so when a piece comes.
     */
    private wasToldLately({ toldAt = 0 }: PackageRow): boolean {
        const passed = this.c.vault.env.now() - toldAt;
        return passed >= 0 && passed < knownForMs;
    }

    /** What a request says about one package, or null if its bytes cannot be read. */
    private async entry(p: PackageRow): Promise<{ manifest: string; content?: string } | null> {
        const content = p.parts[0] as Part;
        // After a failure the content goes up in pieces that can be resumed, and so does what makes the request
        // larger than a piece, or a line that carries pieces only would never carry this record.
        const all = p.manifest.length + (content.size * 4) / 3 + perPackage;
        const inline = content.size <= largestInline && all <= this.c.pace.chunk && p.attempts === 0;
        if (!inline || content.have === content.size) return { manifest: p.manifest };
        const bytes = await this.read(p, 0, 0, content.size);
        return bytes && { manifest: p.manifest, content: base64url(bytes) };
    }

    /**
     * Sealed bytes of one part, or null if they cannot be read. Then only this package stops: it is
     * tried again if the storage may only have been out of reach, and needs a person if the bytes are
     * lost, who can have it made again from the answers.
     */
    private async read(p: PackageRow, part: number, from: number, length: number): Promise<Bytes | null> {
        try {
            return await readSealed(this.c.vault, p, part, from, length);
        } catch (e) {
            if (!isOwnFault(e)) throw e;
            if (e.code === 'storage_unavailable' && p.attempts + 1 < mostReads) await this.fail(p, e);
            else await this.giveUp(p);
            return null;
        }
    }

    private async post(batch: PackageRow[], packages: object[]): Promise<void> {
        let results: PackageResult[] | null;
        const body = jsonBody({ packages });
        this.c.sending(batch.map((p) => p.id));
        const under = this.c.pace.begin(body.length);
        try {
            const answer = await this.c.client.send({
                method: 'POST',
                path: '/osp/v1/packages',
                body,
            });
            results = readResults(await answer.json(4 << 20));
            under.passed();
        } catch (e) {
            under.failed(e);
            await this.blame(e, batch, { alone: true });
            if (!concernsRequest(e)) throw e;
            if (batch.length === 1) return this.fail(batch[0] as PackageRow, e, { alone: true });
            // One of them is the trouble. Alone, the others still get through.
            for (const [i, p] of batch.entries()) await this.post([p], [packages[i] as object]);
            return;
        }
        if (results?.length !== batch.length || results.some((r, i) => r.package !== batch[i]?.id)) {
            throw new DeviceError('server_error', { status: 200 });
        }
        for (const [i, r] of results.entries()) await this.learn(batch[i] as PackageRow, r);
    }

    private async learn(p: PackageRow, r: PackageResult): Promise<void> {
        if (p.alone) await this.update(p, { alone: false });
        if (r.state === 'complete') return this.settle(p, r.receipt);
        // The server could not deal with this one now. Nothing is wrong with it, nor with the others.
        if (r.state === 'failed') {
            return this.fail(p, new DeviceError('busy', { status: 200, reason: r.code || 'busy' }));
        }
        if (r.state !== 'incomplete') return this.fail(p, new DeviceError('server_error', { status: 200 }));
        const have = new Map(r.missing.map((m) => [m.sha256, m.have]));
        const parts = p.parts.map((part) => ({
            ...part,
            have: Math.min(part.size, have.get(part.sha256) ?? part.size),
        }));
        // The answer to a piece may have been lost, but not the piece.
        const further = parts.some((part, i) => part.have > (p.parts[i] as Part).have);
        const toldAt = this.c.vault.env.now();
        await this.update(p, { parts, toldAt, ...(further && this.further()) });
        if (r.missing.length > 0) this.open.set(p.id, p);
        // Nothing is missing and still there is no receipt: ask again later.
        else await this.fail(p, new DeviceError('busy', { status: 200 }));
    }

    // ---- Everything that goes up in pieces ----

    private async parts(which: (i: number, part: Part) => boolean): Promise<void> {
        for (const p of this.open.values()) {
            for (const [i, part] of p.parts.entries()) {
                if (part.have === part.size || !which(i, part)) continue;
                // One small piece of one large file is enough for a connection that is only fair.
                if (this.trickling || this.c.stopped()) return;
                if (!(await this.upload(p, i))) break;
            }
        }
    }

    /** Sends one part as far as the connection allows. False when the package is done or has to wait. */
    private async upload(p: PackageRow, i: number): Promise<boolean> {
        const part = p.parts[i] as Part;
        const cargo = i === 0 ? 'data' : cargoOf(part.size);
        for (let misses = 0; part.have < part.size;) {
            const rule = allowed(cargo, await this.c.conditions());
            if (rule === 'no' || this.c.stopped()) return false;
            const { env } = this.c.vault;
            if (rule === 'trickle') {
                this.trickling = true;
                if (this.c.pace.trickleAt > env.now()) return false;
                this.c.pace.trickle('up', env.now());
            }
            const chunk = Math.min(this.c.pace.chunk, rule === 'trickle' ? firstChunk : largestChunk);
            const before = part.have;
            const answer = await this.patch(p, i, Math.min(part.size - part.have, chunk));
            if (!answer) return false;
            if (answer === 'smaller') continue;
            if (answer.receipt !== undefined) {
                await this.settle(p, answer.receipt);
                return false;
            }
            part.have = Math.min(part.size, answer.have);
            await this.update(p, { parts: p.parts, ...(part.have > before && this.further()) });
            if (part.have <= before && (!answer.corrected || ++misses > 3)) {
                // The server threw the part away because its hash was wrong, or keeps changing its mind.
                // That all of it arrived is no reason to send all of it again soon, every time.
                const thrownAway = (p.thrownAway ?? 0) + 1;
                const error = new DeviceError('server_error', { status: 409 });
                await this.fail(p, error, { thrownAway, attempts: thrownAway });
                return false;
            }
            if (rule === 'trickle') return false;
        }
        return true;
    }

    /**
     * Sends one piece. Returns what the server has then, or null if it refused this request or there was
     * nothing to send. "smaller" when the piece was too large for something on the way.
     */
    private async patch(
        p: PackageRow,
        i: number,
        length: number,
    ): Promise<{ have: number; corrected: boolean; receipt?: string } | 'smaller' | null> {
        const part = p.parts[i] as Part;
        const body = await this.read(p, i, part.have, length);
        if (!body) return null;
        this.c.sending([p.id]);
        const under = this.c.pace.begin(length);
        try {
            const res = await this.c.client.send({
                method: 'PATCH',
                path: `/osp/v1/packages/${p.id}/blobs/${part.sha256}`,
                headers: { 'Upload-Offset': String(part.have) },
                body,
                type: 'application/octet-stream',
                expect: [409],
            });
            const answer = await res.json(1 << 20);
            under.passed();
            const { have, state, receipt } = answer;
            if (state === 'complete' && typeof receipt === 'string') {
                return { have: part.size, corrected: false, receipt };
            }
            // 409 is not a fault: an answer was lost, and the server says where to go on.
            if (Number.isSafeInteger(have) && (have as number) >= 0) {
                return { have: have as number, corrected: res.status === 409 };
            }
            await this.fail(p, new DeviceError('server_error', { status: res.status }));
            return null;
        } catch (e) {
            if (under.failed(e)) return 'smaller';
            // The piece may have arrived all the same, or the server does not know the package any more.
            await this.update(p, { toldAt: 0 });
            await this.blame(e, [p]);
            if (!concernsRequest(e)) throw e;
            await this.fail(p, e);
            return null;
        }
    }

    // ---- Outcomes ----

    /** The server has more than before. Says what that changes about a package. */
    private further(): Partial<PackageRow> {
        this.c.progress();
        return { attempts: 0, reason: '' };
    }

    /**
     * Acts on a receipt that the site signed for exactly this manifest. Any other is as good as none.
     */
    private async settle(p: PackageRow, message: string): Promise<void> {
        const { vault } = this.c;
        const person = await vault.personRow();
        const receipt = await believeReceipt(person, p, message);
        if (!receipt) return this.fail(p, new DeviceError('bad_receipt'));
        this.open.delete(p.id);
        const { status, reason } = receipt;
        const outcome = { status, reason, at: vault.env.now() };
        try {
            await vault.db.write([...settleStores], (tx) =>
                settlePackage(tx, p.id, outcome, person.wrapping === null),
            );
        } catch (e) {
            if (!isCode(e, 'storage_full')) throw e;
            // The server gives the receipt once more when it is asked again.
            this.error = e;
            return;
        }
        this.settled++;
        this.c.progress();
        vault.changed('records', 'rows');
        // The record is in another store of this person, which has to hear about it.
        if (p.recordIn) vault.changed('people');
    }

    /** Lets one package wait, longer after every failure, without holding up the others. */
    private async fail(p: PackageRow, error: DeviceError, more: Partial<PackageRow> = {}): Promise<void> {
        const attempts = more.attempts ?? p.attempts + 1;
        const { waitMs = 0 } = error.facts;
        this.error = error;
        this.open.delete(p.id);
        this.c.failed.add(p.id);
        this.c.sending([]);
        const { env } = this.c.vault;
        const nextAt = env.now() + waitAfter(attempts, env.random(), waitMs);
        await this.update(p, {
            ...more,
            attempts,
            nextAt,
            askedUntil: waitMs && Math.min(nextAt, env.now() + waitMs),
            reason: error.facts.reason ?? error.code,
        });
    }

    /** Lets one package wait until a person has it made again, or asks to try it once more. */
    private async giveUp(p: PackageRow): Promise<void> {
        this.error = new DeviceError('damaged');
        this.open.delete(p.id);
        this.c.sending([]);
        await this.update(p, { state: 'attention', reason: unreadable });
    }

    /** After a fault inside the server these packages go last: one of them may cause it. */
    private async blame(e: unknown, packages: PackageRow[], more?: Partial<PackageRow>): Promise<void> {
        if (!isBroken(e)) return;
        for (const p of packages) await this.fail(p, e, more);
    }

    private async update(p: PackageRow, change: Partial<PackageRow>): Promise<void> {
        Object.assign(p, change);
        const note = this.c.vault.db.write(['outbox'], async (tx) => {
            const row = await tx.objectStore('outbox').get(p.id);
            if (row) await tx.objectStore('outbox').put({ ...row, ...change });
        });
        // Sending does not depend on it: the server says what it has when it is asked again.
        await ifRoom(note);
        this.c.vault.changed('records');
    }
}

/** The server has the answers, but not every file. */
const lacksOnlyFiles = ({ parts: [content, ...files] }: PackageRow): boolean =>
    content?.have === content?.size && files.some((file) => file.have < file.size);

const isBroken = (e: unknown): e is DeviceError => isCode(e, 'server_error') && (e.facts.status ?? 0) >= 500;

/** True while the server cannot take in records. What else it has to say may still come through. */
export const takesNone = (e: unknown): e is DeviceError => isCode(e, 'busy') || isBroken(e);

/** True for refusals that concern this one request, not the device or the connection. */
export function concernsRequest(e: unknown): e is DeviceError {
    if (!(e instanceof DeviceError)) return false;
    const { status = 0, reason } = e.facts;
    if (e.code === 'busy') return reason === 'too_many_open';
    return e.code === 'refused' || (e.code === 'server_error' && status >= 400 && status < 500);
}
