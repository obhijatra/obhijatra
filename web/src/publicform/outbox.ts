// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive } from 'vue';
import { type Opening, Refusal, refusalOf, Server, type Sum } from './server';
import type { Fate, Store, WaitingFile, WaitingRow } from './store';

// Sends finished records, one after the other, until the server has said of each that it has it. Only then does the
// browser forget them. What does not get through is tried again by itself, later and later, and at once when the
// connection comes back.

export interface Parcel {
    readonly id: string;
    readonly link: string;
    readonly title: string;
    readonly finished: number;
    /** Only this page has it, because the browser keeps nothing or has no room: closing the page loses it. */
    readonly loose: boolean;
    /** Bytes of files that have left, and of all. */
    sent: number;
    total: number;
    /**
     * `waiting`: it is tried again by itself. `refused`: only a person can do something about it. `deleted`: somebody
     * has taken it back in another tab.
     */
    state: 'waiting' | 'sending' | 'sent' | 'refused' | 'deleted';
    /** Why it is still here. */
    why: string;
    /** All of it has left once, and no answer came: the server may have it. */
    left: boolean;
}

/** A sum that has to be solved before the records of a link can go: their pass is used up or too old. */
export interface Asked {
    readonly token: string;
    readonly link: string;
    readonly sum: Sum;
}

/** A record that the browser does not keep. */
export interface Loose {
    /** Its sealed files, by their fingerprints. */
    readonly files: ReadonlyMap<string, Blob>;
    /** Called once it has arrived or was taken back, with whether the office has it or may have it. */
    readonly gone?: (used: boolean) => Promise<unknown>;
}

/** A page that stays open for long tries at least this often. */
const LONGEST = 5 * 60_000;
const SHORTEST = 4_000;
const LOCK = 'obhijatra-forms-send';

/** With these the server says that it does not have a record (contracts/public-v1.md, section 5). */
const NOT_THERE = ['link_closed', 'link_paused', 'link_full', 'already_answered', 'files_missing'];

/** These pass by themselves. Files that are missing again and again had to make way, because the disk is nearly full. */
const WAITS = ['link_paused', 'link_early', 'files_missing'];

/** With these it did not take the record just now. Of an earlier try that got no answer they say nothing. */
const notTaken = ({ code, status }: Refusal): boolean =>
    code === 'disk_full' || (status >= 400 && status < 500 && status !== 408);

/** The record is no longer one that waits: another tab has sent it, or its person has taken it back. */
class Gone extends Error {
    constructor(readonly fate: 'sent' | 'deleted') {
        super(fate);
    }
}

export class Outbox {
    readonly view = reactive({
        parcels: [] as Parcel[],
        sum: null as Asked | null,
    });
    private running = false;
    private again = false;
    private timer: ReturnType<typeof setTimeout> | undefined;
    private failures = 0;
    /** In the order of finishing: what an earlier visit has left comes first. */
    private rows: WaitingRow[] = [];
    private readonly loose = new Map<string, Loose>();
    /** Somebody is taking these back, and no more of them may leave. */
    private readonly unwanted = new Set<string>();
    /** What is on its way now. */
    private going: { id: string; stop: AbortController } | null = null;

    constructor(
        /** Null where the browser keeps nothing. */
        private readonly store: Store | null,
        private readonly server = (token: string) => new Server(token),
    ) {}

    /** Takes up what earlier visits have left, also those whose answers the server did not want then. */
    async start(): Promise<void> {
        addEventListener('online', this.now);
        document.addEventListener('visibilitychange', this.now);
        for (const row of (await this.store?.waiting()) ?? []) this.take({ ...row, refused: '' });
        this.now();
    }

    stop(): void {
        clearTimeout(this.timer);
        removeEventListener('online', this.now);
        document.removeEventListener('visibilitychange', this.now);
    }

    /** A record has just been finished. */
    add(row: WaitingRow, loose?: Loose): Parcel {
        if (loose) this.loose.set(row.id, loose);
        const parcel = this.take(row);
        this.failures = 0;
        this.now();
        return parcel;
    }

    private take(row: WaitingRow): Parcel {
        if (!this.rows.some((r) => r.id === row.id)) {
            this.rows.push(row);
            this.view.parcels.push({
                id: row.id,
                link: row.link,
                title: row.title,
                finished: row.finished,
                loose: this.loose.has(row.id),
                sent: 0,
                total: row.files.reduce((n, f) => n + f.size, 0),
                state: 'waiting',
                why: '',
                left: row.left === true,
            });
        }
        return this.parcel(row.id)!;
    }

    parcel = (id: string): Parcel | undefined => this.view.parcels.find((p) => p.id === id);

    /** Whether a record of this link is here that has not arrived. */
    holds = (link: string): boolean => this.rows.some((r) => r.link === link);

    /** Whether closing the page would lose a finished record. */
    get wouldLose(): boolean {
        return this.rows.some((r) => this.loose.has(r.id));
    }

    /** Tries everything that waits. */
    readonly now = (): void => {
        if (document.visibilityState === 'hidden') return;
        clearTimeout(this.timer);
        this.again = true;
        if (this.running) return;
        this.running = true;
        void this.run().finally(() => (this.running = false));
    };

    /** Another try for what the server did not take. */
    retry(id: string): void {
        const row = this.rows.find((r) => r.id === id);
        const parcel = this.parcel(id);
        if (!row || !parcel) return;
        row.refused = '';
        Object.assign(parcel, { state: 'waiting', why: '' });
        this.now();
    }

    /**
     * Takes a record back. Gives whether the server has it all the same: it may, when all of it had left before an
     * answer came.
     */
    async remove(id: string): Promise<'no' | 'maybe' | 'yes'> {
        const row = this.rows.find((r) => r.id === id);
        if (!row) return this.parcel(id)?.state === 'sent' ? 'yes' : 'no';
        this.unwanted.add(id);
        try {
            if (this.going?.id === id) this.going.stop.abort();
            const { sent, left } = (await this.store?.forget(row)) ?? {
                sent: false,
                left: row.left === true,
            };
            this.drop(row, sent ? 'sent' : 'deleted', sent || left);
            this.view.parcels = this.view.parcels.filter((p) => p.id !== id);
            return sent ? 'yes' : left ? 'maybe' : 'no';
        } finally {
            this.unwanted.delete(id);
            // It could not be taken back, so it goes on.
            if (this.rows.includes(row)) this.now();
        }
    }

    /** The sum is solved: what waited for it goes on. */
    async passed(link: string, pass: string): Promise<void> {
        if (this.view.sum?.link === link) this.view.sum = null;
        await this.store?.changeLink(link, { pass }).catch(() => {});
        for (const row of this.rows.filter((r) => r.link === link)) await this.change(row, { pass });
        this.now();
    }

    private async run(): Promise<void> {
        while (this.again) {
            this.again = false;
            // Two tabs must not send the same record at the same time; it would do no harm, but cost data.
            const wait = await navigator.locks.request(LOCK, { ifAvailable: true }, (lock) =>
                lock ? this.round() : SHORTEST,
            );
            if (wait && !this.again) this.timer = setTimeout(this.now, wait);
        }
    }

    /** One try for each. Gives how long to wait for the next round; 0: there is nothing to wait for. */
    private async round(): Promise<number> {
        let wait = 0;
        for (const row of this.rows.slice()) {
            const parcel = this.parcel(row.id);
            if (!parcel || row.refused || this.unwanted.has(row.id) || this.view.sum?.link === row.link)
                continue;
            const stop = new AbortController();
            this.going = { id: row.id, stop };
            try {
                await this.send(row, parcel, stop.signal);
                await this.store?.arrived(row.id).catch(() => {});
                this.drop(row, 'sent');
                this.failures = 0;
            } catch (e) {
                if (e instanceof Gone) {
                    this.drop(row, e.fate);
                    continue;
                }
                if (stop.signal.aborted) {
                    parcel.state = 'waiting';
                    continue;
                }
                const why = refusalOf(e);
                const { sum } = why.more;
                if (why.code === 'pass_needed' && sum) {
                    await this.store?.changeLink(row.link, { pass: '' }).catch(() => {});
                    // One sum at a time. The records of another link ask for theirs when this one is solved.
                    this.view.sum ??= { token: row.token, link: row.link, sum };
                    Object.assign(parcel, { state: 'waiting', why: 'pass_needed' });
                } else if (why.passes || WAITS.includes(why.code)) {
                    Object.assign(parcel, { state: 'waiting', why: why.code });
                    this.failures++;
                    wait = Math.max(wait, why.wait, Math.min(LONGEST, SHORTEST * 2 ** this.failures));
                    // Without a connection the others will not get through either.
                    if (why.code === 'no_connection') {
                        for (const p of this.view.parcels) if (p.state === 'waiting') p.why ||= why.code;
                        break;
                    }
                } else {
                    await this.change(row, { refused: why.code });
                    Object.assign(parcel, { state: 'refused', why: why.code });
                }
            } finally {
                this.going = null;
            }
        }
        // Not everybody in a hall asks again at the same moment.
        return Math.round(wait * (0.8 + 0.4 * Math.random()));
    }

    /** It waits no more. */
    private drop(row: WaitingRow, state: 'sent' | 'deleted', used = state === 'sent'): void {
        if (!this.rows.includes(row)) return;
        this.rows = this.rows.filter((r) => r !== row);
        const parcel = this.parcel(row.id);
        if (parcel) Object.assign(parcel, { state, why: '' }, state === 'sent' && { sent: parcel.total });
        void this.loose.get(row.id)?.gone?.(used);
        this.loose.delete(row.id);
        // A sum that nothing waits for would only be in the way.
        if (this.view.sum && !this.holds(this.view.sum.link)) this.view.sum = null;
    }

    private async fate(row: WaitingRow): Promise<Fate> {
        if (!this.store || this.loose.has(row.id)) return 'waits';
        return this.store.fate(row.id).catch((): Fate => 'waits');
    }

    /** Before anything leaves: another tab may have sent the record meanwhile, or its person has deleted it there. */
    private async ask(row: WaitingRow): Promise<void> {
        const fate = await this.fate(row);
        if (fate !== 'waits') throw new Gone(fate);
    }

    private async send(row: WaitingRow, parcel: Parcel, stop: AbortSignal): Promise<void> {
        const server = this.server(row.token);
        await this.ask(row);
        // A pass can have been used up by the record before this one, and files can have waited for too long.
        for (let tries = 1, passes = 1; ;) {
            Object.assign(parcel, { state: 'sending', sent: 0 });
            let full: Refusal | null = null;
            try {
                for (const f of row.files) {
                    if (!f.receipt && !full) full = await this.sendFile(row, f, parcel, server, stop);
                    parcel.sent += f.size;
                }
                await this.sendRecord(row, parcel, server, stop);
                return;
            } catch (e) {
                if (e instanceof Gone || stop.aborted) throw e;
                const why = refusalOf(e);
                // Files that the server does not want cannot be sent again either.
                if (full && why.code === 'files_missing') throw full;
                if (why.code === 'files_missing') {
                    const gone = new Set(why.more.files);
                    const files = row.files.map((f, i) => (gone.has(i) ? { ...f, receipt: '' } : f));
                    await this.change(row, { files });
                    if (++tries > 3) throw why;
                } else if (why.code === 'pass_needed' && ++passes <= 3) await this.newPass(row, server);
                else throw why;
            }
        }
    }

    /**
     * Sends one file and writes down its receipt. Gives why the server wants no more files, if the link is full or
     * used. The record may be there all the same, when only its receipt was lost: the answer to the record tells.
     */
    private async sendFile(
        row: WaitingRow,
        { sha256 }: WaitingFile,
        parcel: Parcel,
        server: Server,
        stop: AbortSignal,
    ): Promise<Refusal | null> {
        await this.ask(row);
        const loose = this.loose.get(row.id);
        const bytes = loose ? loose.files.get(sha256) : await this.store?.sealed(row.id, sha256);
        // The browser has lost it, and without it the record is not what its person sent.
        if (!bytes) throw new Refusal('record_lost', 410);
        const before = parcel.sent;
        const others = row.files.filter((f) => !f.receipt && f.sha256 !== sha256);
        try {
            const receipt = await server.upload(sha256, bytes, row.pass, {
                stop,
                record: row.id,
                rest: others.reduce((n, f) => n + f.size, 0),
                onProgress: (n) => (parcel.sent = before + Math.min(n, bytes.size)),
            });
            const files = row.files.map((f) => (f.sha256 === sha256 ? { ...f, receipt } : f));
            await this.change(row, { files });
            return null;
        } catch (e) {
            const why = refusalOf(e);
            if (why.code !== 'link_full' && why.code !== 'already_answered') throw e;
            return why;
        } finally {
            parcel.sent = before;
        }
    }

    private async sendRecord(
        row: WaitingRow,
        parcel: Parcel,
        server: Server,
        stop: AbortSignal,
    ): Promise<void> {
        await this.ask(row);
        const before = parcel.left;
        const mark = async (left: boolean) => {
            if (parcel.left === left) return;
            parcel.left = left;
            await this.change(row, { left });
        };
        try {
            await server.record(
                {
                    instance: row.instance,
                    version_id: row.version,
                    mode: row.mode,
                    content: row.content,
                    files: row.files.map((f) => f.receipt),
                    finished_ago: Math.max(0, Date.now() - row.finished),
                },
                row.pass,
                { stop, record: row.id, onLeft: () => void mark(true) },
            );
        } catch (e) {
            const why = refusalOf(e);
            if (NOT_THERE.includes(why.code)) await mark(false);
            else if (notTaken(why)) await mark(before);
            throw e;
        }
    }

    private async newPass(row: WaitingRow, server: Server): Promise<void> {
        const { pass, sum, answered }: Opening = await server.opening();
        if (pass) return this.change(row, { pass });
        if (answered) throw new Refusal('already_answered', 409);
        throw new Refusal('pass_needed', 403, 0, sum ? { sum } : {});
    }

    private async change(
        row: WaitingRow,
        change: Partial<Pick<WaitingRow, 'files' | 'pass' | 'refused' | 'left'>>,
    ): Promise<void> {
        Object.assign(row, change);
        // If it cannot be written down, the next visit does a little more work.
        if (!this.loose.has(row.id)) await this.store?.changeWaiting(row.id, change).catch(() => {});
    }
}
