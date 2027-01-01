// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive } from 'vue';
import { type Opening, Refusal, refusalOf, Server, type Sum } from './server';
import type { Store, WaitingRow } from './store';

// Sends finished records, one after the other, until the server has said of each that it has it. Only then does the
// browser forget them. What does not get through is tried again by itself, later and later, and at once when the
// connection comes back.

export interface Parcel {
    readonly id: string;
    readonly link: string;
    readonly title: string;
    readonly finished: number;
    /** Bytes of files that have left, and of all. */
    sent: number;
    total: number;
    /** `waiting`: it is tried again by itself. `refused`: only a person can do something about it. */
    state: 'waiting' | 'sending' | 'sent' | 'refused';
    /** Why it is still here. */
    why: string;
}

/** A page that stays open for long tries at least this often. */
const LONGEST = 5 * 60_000;
const SHORTEST = 4_000;
const LOCK = 'obhijatra-forms-send';

export class Outbox {
    readonly view = reactive({
        parcels: [] as Parcel[],
        /** Before these can go, a sum has to be solved again: the pass is used up or too old. */
        sum: null as { token: string; link: string; sum: Sum } | null,
    });
    private running = false;
    private again = false;
    private timer: ReturnType<typeof setTimeout> | undefined;
    private failures = 0;
    /** In the order of finishing: what an earlier visit has left comes first. */
    private rows: WaitingRow[] = [];

    constructor(
        /** Null where the browser keeps nothing. */
        private readonly store: Store | null,
        private readonly files: (record: string, sha256: string) => Promise<Blob | undefined>,
        private readonly server = (token: string) => new Server(token),
    ) {}

    /** Takes up what earlier visits have left, also those whose answers the server did not want then. */
    async start(): Promise<void> {
        for (const row of (await this.store?.waiting()) ?? []) this.take({ ...row, refused: '' });
        addEventListener('online', this.now);
        document.addEventListener('visibilitychange', this.now);
        this.now();
    }

    stop(): void {
        clearTimeout(this.timer);
        removeEventListener('online', this.now);
        document.removeEventListener('visibilitychange', this.now);
    }

    /** A record has just been finished. */
    add(row: WaitingRow): Parcel {
        const parcel = this.take(row);
        this.failures = 0;
        this.now();
        return parcel;
    }

    /** Sends a record now, where the browser cannot keep it: it is finished only when the server has it. */
    async deliver(row: WaitingRow): Promise<Parcel> {
        const parcel = this.take(row);
        try {
            parcel.state = 'sending';
            await this.send(row, parcel);
            this.done(row, parcel);
            return parcel;
        } catch (e) {
            await this.remove(row.id);
            const why = refusalOf(e);
            if (why.more.sum) this.view.sum = { token: row.token, link: row.link, sum: why.more.sum };
            throw why;
        }
    }

    private take(row: WaitingRow): Parcel {
        if (!this.rows.some((r) => r.id === row.id)) {
            this.rows.push(row);
            this.view.parcels.push({
                id: row.id,
                link: row.link,
                title: row.title,
                finished: row.finished,
                sent: 0,
                total: row.files.reduce((n, f) => n + f.size, 0),
                state: 'waiting',
                why: '',
            });
        }
        return this.parcel(row.id)!;
    }

    parcel = (id: string): Parcel | undefined => this.view.parcels.find((p) => p.id === id);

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

    async remove(id: string): Promise<void> {
        await this.store?.forget(id);
        this.rows = this.rows.filter((r) => r.id !== id);
        this.view.parcels = this.view.parcels.filter((p) => p.id !== id);
    }

    /** The sum is solved: what waited for it goes on. */
    async passed(link: string, pass: string): Promise<void> {
        if (this.view.sum?.link === link) this.view.sum = null;
        await this.store?.changeLink(link, { pass });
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
            if (!parcel || row.refused || this.view.sum?.link === row.link) continue;
            // Another tab may have sent it meanwhile, or its person has deleted it there.
            if (this.store && !(await this.store.waits(row.id).catch(() => true))) {
                this.done(row, parcel);
                continue;
            }
            Object.assign(parcel, { state: 'sending', sent: 0 });
            try {
                await this.send(row, parcel);
                await this.store?.forget(row.id).catch(() => {});
                this.done(row, parcel);
                this.failures = 0;
            } catch (e) {
                const why = refusalOf(e);
                const later = why.passes || why.code === 'link_paused' || why.code === 'link_early';
                const { sum } = why.more;
                if (why.code === 'pass_needed' && sum) {
                    await this.store?.changeLink(row.link, { pass: '' }).catch(() => {});
                    this.view.sum = { token: row.token, link: row.link, sum };
                    Object.assign(parcel, { state: 'waiting', why: 'pass_needed' });
                } else if (later) {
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
            }
        }
        // Not everybody in a hall asks again at the same moment.
        return Math.round(wait * (0.8 + 0.4 * Math.random()));
    }

    private done(row: WaitingRow, parcel: Parcel): void {
        this.rows = this.rows.filter((r) => r !== row);
        Object.assign(parcel, { state: 'sent', why: '', sent: parcel.total });
    }

    private async send(row: WaitingRow, parcel: Parcel): Promise<void> {
        const server = this.server(row.token);
        // A pass can have been used up by the record before this one, and files can have waited for too long.
        for (let tries = 1; ; tries++) {
            try {
                for (const [i, f] of row.files.entries()) {
                    if (!f.receipt) {
                        const bytes = await this.files(row.id, f.sha256);
                        // The browser has lost it, and without it the record is not what its person sent.
                        if (!bytes) throw new Refusal('record_lost', 410);
                        const before = parcel.sent;
                        const receipt = await server.upload(f.sha256, bytes, row.pass, (n) => {
                            parcel.sent = before + Math.min(n, f.size);
                        });
                        const files = row.files.map((x, j) => (j === i ? { ...x, receipt } : x));
                        await this.change(row, { files });
                        parcel.sent = before;
                    }
                    parcel.sent += f.size;
                }
                await server.record({
                    pass: row.pass,
                    instance: row.id,
                    version_id: row.version,
                    mode: row.mode,
                    content: row.content,
                    files: row.files.map((f) => f.receipt),
                    finished_ago: Math.max(0, Date.now() - row.finished),
                });
                return;
            } catch (e) {
                const why = refusalOf(e);
                if (tries > 2) throw why;
                if (why.code === 'pass_needed') await this.newPass(row, server);
                else if (why.code === 'files_missing') {
                    const gone = new Set(why.more.files);
                    const files = row.files.map((f, i) => (gone.has(i) ? { ...f, receipt: '' } : f));
                    await this.change(row, { files });
                } else throw why;
                parcel.sent = 0;
            }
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
        change: Partial<Pick<WaitingRow, 'files' | 'pass' | 'refused'>>,
    ): Promise<void> {
        Object.assign(row, change);
        // If it cannot be written down, the next visit does a little more work.
        await this.store?.changeWaiting(row.id, change).catch(() => {});
    }
}
