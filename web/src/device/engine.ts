// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { each, isOwnFault } from './each';
import { DeviceError, type DeviceErrorCode, codeOf, ifRoom, isCode } from './errors';
import { Monitor } from './stability/monitor';
import type { Connection } from './stability/stability';
import { type Conditions, allowed, areLarge } from './sync/allowed';
import { checkIn } from './sync/checkin';
import { Client } from './sync/client';
import { type Order, mustWipe, obey, wipe } from './sync/commands';
import { download } from './sync/download';
import { Pace, Pause, isDue } from './sync/pace';
import { type ClientInfo, type PackOptions, finalise, packAgain } from './sync/pack';
import { type PullContext, filesGoFirst, lookForOrders, pull } from './sync/pull';
import { Push, type PushOutcome, concernsRequest, takesNone } from './sync/push';
import { type FormChoice, formChoices, reform, sendAs } from './sync/reform';
import { unreadable } from './sync/settle';
import { isHome, movedTo } from './sync/site';
import { AutoLock } from './vault/autolock';
import { type Topic, getMeta, putMeta } from './vault/context';
import { type PackageRow, type Part, type PersonRow, isUnsent } from './vault/schema';
import type { Vault } from './vault/vault';

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

/** While something waits, the connection is tried this often, and news are fetched this often; never more often. */
const checkEveryMs = 5 * minute;
const never = Number.POSITIVE_INFINITY;
/** A person waits for as long as this at most to hear what the server orders. */
const answerWithinMs = 10_000;

export interface RecordProgress {
    /** "sending" while its bytes are on their way from this tab. */
    state: 'waiting' | 'sending' | 'attention';
    /** Bytes the server has, and bytes in all. */
    sent: number;
    size: number;
    /** Why it did not go through last time, or why the server refused it; "" if nothing is wrong. */
    reason: string;
    /** When it is tried again; 0 means at the next chance. */
    nextAt: number;
    /** The form is set so that it goes only when the person presses "Send now". */
    byHand: boolean;
    /** The server lacks only files over 1 MiB of it. While filesHeld is true it waits for Wi-Fi. */
    largeOnly: boolean;
}

/** Everything screens show about sending and receiving. */
export interface SyncState {
    connection: Connection;
    activity: 'idle' | 'checking' | 'sending' | 'receiving';
    locked: boolean;
    /** Finished records that the server does not have yet, those that need attention included. */
    unsent: number;
    attention: number;
    drafts: number;
    /** By record ID, for every unsent record. */
    progress: ReadonlyMap<string, RecordProgress>;
    /** Files that forms still lack. */
    formFilesMissing: number;
    /** Those are all over 1 MiB. While filesHeld is true they wait for Wi-Fi. */
    formFilesLarge: boolean;
    /**
     * Files over 1 MiB wait for Wi-Fi now: the administrator or the person wants that, and the network is
     * metered.
     */
    filesHeld: boolean;
    /** When everything was last exchanged without a fault; 0 for never. */
    lastSync: number;
    /**
     * When the server last gave news, also if it could not take the records; 0 for never. The limit for time
     * offline counts from here.
     */
    lastContact: number;
    /** What went wrong last time; null after a success. */
    error: DeviceErrorCode | null;
    /** When the next try after a failure is due; 0 if none is planned. */
    nextTry: number;
    /** Set when this device's clock is wrong by days. */
    clockSkewMs: number | null;
    /**
     * No news from the server for longer than the administrator allows. The store does not open again
     * before there are; "Send now" fetches them, also while it is locked.
     */
    offlineTooLong: boolean;
    /** The server does not accept this device any more, and why. Finished records are still sent. */
    refused: PersonRow['refused'];
    /**
     * The office wants the app to be opened at this address from now on. What is stored here cannot be
     * taken along, so everything has to be sent first; "" while this address is right.
     */
    movedTo: string;
    /** This app is too old to begin new records. */
    updateNeeded: boolean;
    /**
     * Forms for which the server names other keys than the person has accepted; see
     * FormSummary.sealingQuestion. Known only while the store is open.
     */
    keysChanged: readonly string[];
}

interface ManualRun {
    overMobileData: boolean;
    done: () => void;
}

/** What waits to be done. */
interface Work {
    /** Packages whose turn it is. */
    due: string[];
    /** When the next package that failed may be tried again. */
    nextAt: number;
    /** Anything at all: then the connection is checked now and then. */
    waiting: boolean;
}

/**
 * Keeps one person's data in step with the server: decides when to try, runs the parts in order and
 * says how it is going. Only one tab at a time does the work; the state is the same in all of them.
 */
export class SyncEngine {
    private current: SyncState = {
        connection: 'checking',
        activity: 'idle',
        locked: true,
        unsent: 0,
        attention: 0,
        drafts: 0,
        progress: new Map(),
        formFilesMissing: 0,
        formFilesLarge: false,
        filesHeld: false,
        lastSync: 0,
        lastContact: 0,
        error: null,
        nextTry: 0,
        clockSkewMs: null,
        offlineTooLong: false,
        refused: '',
        movedTo: '',
        updateNeeded: false,
        keysChanged: [],
    };
    private readonly listeners = new Set<(s: SyncState) => void>();
    private readonly autoLock: AutoLock;
    private readonly clearUp: (() => void)[] = [];

    private readonly client: Client;
    private readonly monitor: Monitor;
    private readonly pace: Pace;
    private readonly troubled = new Map<string, { failures: number; nextAt: number }>();
    /** Packages that have failed since the person last pressed "Send now". */
    private readonly failedSince = new Set<string>();

    private running: Promise<void> | undefined;
    private stopping = false;
    private wake = new AbortController();
    private manual: ManualRun[] = [];

    /** When the connection is to be checked again. */
    private checkAt = 0;
    /**
     * Nothing has been tried on this connection since the app was opened, since the system reported
     * another network, or since a check did not get through.
     */
    private untried = true;
    /** News are wanted: at the start, on another network, after unlocking, when the app is shown, and now and then. */
    private newsWanted = true;
    /** When they last came; 0 to ask again at the next chance. */
    private newsCame = 0;
    /** This device cannot deal with the news now. Records do not wait for that. */
    private readonly newsPause = new Pause();
    /** The server takes in no records now. News and orders do not wait for that. */
    private readonly sendPause = new Pause();
    /** The server cannot be told how this device is doing. Nothing else waits for that. */
    private readonly reportPause = new Pause();
    private purgeAt = 0;
    /** When it was last decided what to do. */
    private turnedAt = 0;
    /** Nothing at all is exchanged now. */
    private readonly pause = new Pause();
    private readonly pauses = [this.pause, this.newsPause, this.sendPause, this.reportPause];
    /** Packages that were due when we last looked, to tell new ones. */
    private seen = new Set<string>();
    private sending: string[] = [];
    /** The person has said that large files go now all the same. */
    private overMobileData = false;
    private refreshing: Promise<void> | undefined;
    private refreshAgain = false;

    /**
     * finished is called when nothing is left of a store that was only an outbox, so that the last
     * traces can be removed.
     */
    constructor(
        readonly vault: Vault,
        person: PersonRow,
        readonly about: () => ClientInfo,
        private readonly finished: () => void = () => {},
    ) {
        this.autoLock = new AutoLock(vault);
        this.monitor = new Monitor(vault.env, async () => isHome(vault, await this.client.hello()));
        this.client = new Client(vault.env, person.url, person.site, person.requestKey, this.monitor);
        this.pace = new Pace(
            vault.env,
            () => this.monitor.speed,
            // If it cannot be stored, the next sitting learns it again.
            (sizes) =>
                void vault.db
                    .write(['meta'], (tx) => putMeta(tx.objectStore('meta'), 'sizes', sizes))
                    .catch(() => {}),
        );
    }

    // ---- For screens ----

    get state(): SyncState {
        return this.current;
    }

    /** Calls fn now and after every change. Returns a function that stops this. */
    subscribe(fn: (s: SyncState) => void): () => void {
        this.listeners.add(fn);
        fn(this.current);
        return () => this.listeners.delete(fn);
    }

    /** Starts working in the background: sending, receiving, and locking after a time without use. */
    start(): void {
        if (this.running) return;
        this.stopping = false;
        const { env } = this.vault;
        this.clearUp.push(
            this.monitor.subscribe((connection) => this.set({ connection })),
            this.vault.subscribe((topics) => this.noticed(topics)),
            env.onNetworkChange(() => {
                this.monitor.networkChanged();
                this.pace.networkChanged();
                this.untried = true;
                this.checkAt = 0;
                this.wantNews();
                // Large files may go now, or have to wait from now on.
                void this.refresh();
            }),
            env.onActivity((what) => {
                if (what === 'shown') this.wantNews();
            }),
        );
        this.autoLock.start();
        void this.refresh();
        this.running = this.loop();
    }

    /** Stops after the step that is running. */
    async stop(): Promise<void> {
        this.stopping = true;
        this.wake.abort();
        for (const undo of this.clearUp.splice(0)) undo();
        this.autoLock.stop();
        await this.running;
        this.running = undefined;
    }

    /**
     * Sends and receives now, whatever the connection looks like and without waiting for the time of
     * the next try. Resolves when done; the state then says how it went.
     */
    async sendNow(o: { overMobileData?: boolean } = {}): Promise<SyncState> {
        if (!this.running || this.stopping) return this.current;
        await new Promise<void>((done) => {
            this.manual.push({ overMobileData: o.overMobileData ?? false, done });
            this.wake.abort();
        });
        return this.current;
    }

    /** Finishes a draft: seals and signs it and puts it in the outbox. */
    finalise(record: string, o: Omit<PackOptions, 'client'> = {}): Promise<void> {
        return finalise(this.vault, record, { ...o, client: this.about() });
    }

    /**
     * Tries a record again that needs attention. It is sealed and signed afresh from the copy on this
     * device, so this needs the open store.
     */
    retry(record: string): Promise<void> {
        return packAgain(this.vault, record, { client: this.about() });
    }

    /**
     * For a record with the reason "unknown_form": forms that the server has under the same name and
     * version, each with its project. The same project comes back by itself; for another one the person
     * chooses. Needs the open store.
     */
    formChoices(record: string): Promise<FormChoice[]> {
        return formChoices(this.vault, record);
    }

    /** Sends a record as one of the forms that formChoices() gave. Nothing is sealed again. */
    sendAs(record: string, form: string): Promise<void> {
        return sendAs(this.vault, record, form);
    }

    /**
     * Asks the server what it orders and whether it still knows this device, and acts on that. To be called
     * before the records go to another store, for then nobody is left to ask: an order to send them once more
     * may have waited for the PIN until now. Without an answer it goes on after ten seconds.
     */
    async hearLast(): Promise<void> {
        const { vault, client } = this;
        if ((await vault.personRow()).refused) return;
        const c = { vault, client, progress: () => {}, stopped: () => this.stopping };
        const late = vault.env.sleep(answerWithinMs).then(() => []);
        let orders: Order[];
        try {
            orders = await Promise.race([lookForOrders(c), late]);
        } catch (e) {
            if (isCode(e, ...cutOff)) await this.noteRefused(e.code as PersonRow['refused']);
            return;
        }
        if (await mustWipe(vault)) await wipe(vault);
        else await obey(vault, orders, { client: this.about() });
    }

    /** Asks for news at the next chance, for example because records came from another store. */
    askForNews(): void {
        this.newsCame = this.newsPause.until = 0;
        this.wantNews();
    }

    /** The person is still there although nothing is being typed, for example during a recording. */
    touch(): void {
        this.autoLock.touch();
    }

    // ---- When ----

    private async loop(): Promise<void> {
        const { db } = this.vault;
        const sizes = db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'sizes'));
        const learnt = await sizes.catch(() => undefined);
        if (learnt) this.pace.remember(learnt);
        while (!this.stopping) {
            this.wake = new AbortController();
            const runs = this.manual.splice(0);
            const wasOpen = this.vault.unlocked;
            let until: number;
            try {
                until = await this.turn(runs);
            } catch (e) {
                until = await this.failed(e, wasOpen);
            }
            this.sending = [];
            this.overMobileData = false;
            this.set({ activity: 'idle' });
            await this.refresh();
            for (const run of runs) run.done();
            if (this.manual.length > 0 || this.stopping) continue;
            // Timers cannot run longer than 24 days; whatever matters wakes the loop anyway.
            const wait = Math.min(day, Math.max(0, until - this.vault.env.now()));
            await this.vault.env.sleep(wait, this.wake.signal);
        }
        for (const run of this.manual.splice(0)) run.done();
    }

    private wantNews(): void {
        if (this.newsMayCome()) this.newsWanted = true;
        this.wake.abort();
    }

    private noticed(topics: Topic[]): void {
        void this.refresh();
        if (topics.includes('lock')) {
            this.autoLock.touch();
            // While it was locked, news could not be stored.
            if (this.vault.unlocked) this.newsCame = 0;
            // A locked store only looks for orders, whatever there was no room for.
            this.newsPause.until = 0;
            this.wantNews();
        }
        if (topics.includes('outbox') || topics.includes('settings')) this.wake.abort();
    }

    /** Decides what to do now, does it, and returns the time at which to look again. */
    private async turn(runs: ManualRun[]): Promise<number> {
        const { env } = this.vault;
        const manual = runs.length > 0;
        this.noticeClock(env.now());
        if (manual) await this.startAfresh(true);
        if (await mustWipe(this.vault)) await wipe(this.vault);
        if (await this.isOver()) {
            this.finished();
            return never;
        }
        // Copies of sent records go when their time has come, whether there is a connection or not.
        if (this.purgeAt <= env.now()) {
            this.purgeAt = env.now() + hour;
            await ifRoom(this.vault.records.purge());
        }

        const lookAgain = await this.newsAgainAt();
        if (lookAgain <= env.now()) this.newsWanted = true;
        const work = await this.look();
        if (!manual && !work.waiting) return lookAgain;
        // A record that was finished a moment ago does not wait for the next regular check.
        if (this.isNew(work.due) || this.isBreakOver()) this.checkAt = 0;
        if (manual || this.checkAt <= env.now()) await this.check();
        else this.monitor.refresh();

        // Checked first, because a connection that turns good ends the wait after failures.
        if (!manual && this.pause.until > env.now()) return Math.min(this.pause.until, this.checkAt);
        this.overMobileData = runs.some((r) => r.overMobileData);
        // Asked before each piece: the network and the rule can change in the middle of a file.
        const conditions = async () => ({
            connection: this.monitor.connection,
            manual,
            holdFiles: await this.holdsFiles(),
        });
        if (allowed('data', await conditions()) === 'no') return this.checkAt;

        const lock = `obhijatra-sync-${this.vault.person}`;
        const outcome = await env.locks.hold(lock, { wait: manual }, async () => {
            let last = await this.round(conditions, manual);
            while (last.again && !this.stopping) last = await this.round(conditions, false);
            return last;
        });
        // Another tab is at it, and hears about new records by itself.
        if (!outcome) return this.checkAt;
        this.pause.end();
        if (await this.isOver()) return env.now();
        const left = await this.look();
        if (!left.waiting) return this.newsAgainAt();
        if (this.isNew(left.due)) return env.now();
        if (outcome.trickling) return Math.min(this.pace.trickleAt, left.nextAt);
        const waits = [this.sendPause.until, this.newsWanted ? this.newsPause.until : 0];
        return Math.min(this.checkAt, left.nextAt, ...waits.filter((until) => until > env.now()));
    }

    /** When the clock was set back, times that were planned before mean nothing any more. */
    private noticeClock(now: number): void {
        if (now < this.turnedAt) {
            this.checkAt = this.newsCame = this.purgeAt = this.pace.trickleAt = 0;
            for (const p of this.pauses) p.cut(true);
        }
        this.turnedAt = now;
    }

    private async check(): Promise<void> {
        this.set({ activity: 'checking' });
        const before = this.monitor.connection;
        // Planned first: when the network changes in the middle, the new one is checked at once.
        this.checkAt = this.vault.env.now() + checkEveryMs;
        const now = await this.monitor.check();
        if (!this.monitor.gotThrough) this.untried = true;
        const better = now === 'good' ? before !== 'good' : now === 'fair' && this.untried;
        if (better) await this.startAfresh(false);
    }

    /**
     * True when the wait after a break of the connection is over and nobody has looked since how the line is
     * now. Then that is done at once, but only once: a line that is gone has to wait for the regular checks.
     */
    private isBreakOver(): boolean {
        const now = this.vault.env.now();
        const lastCheck = this.checkAt - checkEveryMs;
        return [this.pause, this.newsPause].some(
            ({ fault, until }) => isCode(fault, 'no_connection') && lastCheck < until && until <= now,
        );
    }

    private async look(): Promise<Work> {
        const now = this.vault.env.now();
        const { outbox, reports } = await this.vault.db.read(['outbox', 'meta'], async (tx) => ({
            outbox: await tx.objectStore('outbox').getAll(),
            reports: (await getMeta(tx.objectStore('meta'), 'reports')) ?? [],
        }));
        const packages = outbox.filter((p) => p.state === 'waiting' && p.auto);
        const later = packages.filter((p) => !isDue(p.nextAt, now)).map((p) => p.nextAt);
        const files = this.vault.unlocked ? (await this.vault.library.missingFiles()).length : 0;
        return {
            due: packages.filter((p) => isDue(p.nextAt, now)).map((p) => p.id),
            nextAt: Math.min(never, ...later),
            waiting: this.newsWanted || packages.length > 0 || files > 0 || reports.length > 0,
        };
    }

    /** True if a package has become due since the last time this was asked. */
    private isNew(due: string[]): boolean {
        const fresh = due.some((id) => !this.seen.has(id));
        this.seen = new Set(due);
        return fresh;
    }

    /**
     * Forgets earlier failures: the person asked, or the connection has become good or is untried. Only the
     * person ends a wait that the server has asked for.
     */
    private async startAfresh(byPerson: boolean): Promise<void> {
        this.untried = false;
        for (const p of this.pauses) p.cut(byPerson);
        this.troubled.clear();
        if (byPerson) this.failedSince.clear();
        const { device } = await this.vault.personRow();
        const forget = this.vault.db.write(['outbox'], async (tx) => {
            for (const p of await tx.objectStore('outbox').getAll()) {
                // The storage may have been out of reach for a time, so its bytes get another chance.
                const lost = p.state === 'attention' && p.reason === unreadable && p.device === device;
                if (!lost && p.nextAt === 0) continue;
                const nextAt = byPerson ? 0 : Math.min(p.nextAt, p.askedUntil ?? 0);
                const fresh = { attempts: 0, nextAt, ...(lost && { state: 'waiting' as const, reason: '' }) };
                await tx.objectStore('outbox').put({ ...p, ...fresh });
            }
        });
        await ifRoom(forget);
    }

    private async failed(e: unknown, wasOpen: boolean): Promise<number> {
        // The store was locked half-way. What needs it waits for the next unlock.
        if (wasOpen && isCode(e, 'locked')) return this.vault.env.now();
        this.pause.begin(this.vault.env, e);
        this.set({ error: codeOf(e) });
        if (isCode(e, ...cutOff)) {
            // If this cannot be stored now, the next refusal tries again.
            await this.noteRefused(e.code as PersonRow['refused']).catch(() => {});
        }
        // Checks go on during the wait, and one that became due meanwhile is made now. Without a plan it
        // did not come to one: what is wrong is on this device.
        const planned = this.checkAt > this.turnedAt;
        return planned ? Math.min(this.pause.until, this.checkAt) : this.pause.until;
    }

    private async noteRefused(refused: PersonRow['refused']): Promise<void> {
        await this.vault.changePerson((row) => (row.refused === refused ? row : { ...row, refused }));
        this.vault.changed('people');
    }

    /** True while large files have to wait for Wi-Fi. */
    private async holdsFiles(): Promise<boolean> {
        if (this.overMobileData || this.vault.env.network().metered !== true) return false;
        return this.vault.db.read(['meta'], async (tx) => {
            const meta = tx.objectStore('meta');
            return ((await getMeta(meta, 'rules'))?.wifiOnly || (await getMeta(meta, 'wifiOnly'))) ?? false;
        });
    }

    // ---- What ----

    /**
     * One exchange with the server. A device that was cut off is still allowed to hand in finished
     * records, and an order to wipe may wait for it, so a refusal of one part does not end the rest.
     * Nor does a server that has no room for records.
     */
    private async round(
        conditions: () => Promise<Conditions>,
        manual: boolean,
    ): Promise<PushOutcome & { again: boolean }> {
        const { vault, client, pace, troubled } = this;
        const { env } = vault;
        const progress = () => this.pause.progress();
        /** Large files can take hours. So they make way for news that are due, and go on after them. */
        let makesWay = false;
        const newsFirst = () => makesWay && this.newsAreDue();
        const stopped = () => this.stopping || newsFirst();
        const common = { vault, client, pace, troubled, conditions, progress, stopped };
        const push = new Push({
            ...common,
            failed: this.failedSince,
            sending: (packages) => {
                this.sending = packages;
                void this.refresh();
            },
            // News that get through say nothing about whether the server takes records.
            progress: () => {
                progress();
                this.sendPause.progress();
            },
        });
        let refusal: DeviceError | undefined;
        const accepted = async (work: () => Promise<unknown>) => {
            try {
                await work();
                return true;
            } catch (e) {
                if (!isCode(e, 'device_revoked', 'account_disabled')) throw e;
                refusal = e;
                return false;
            }
        };

        let sends = this.sendPause.until <= env.now();
        let turnedAway = false;
        let paused = false;
        /** Hands in records for as long as the server takes any. */
        const hand = async (work: () => Promise<void>) => {
            if (!sends) return;
            try {
                sends = await accepted(work);
                turnedAway = !sends;
            } catch (e) {
                if (!takesNone(e)) throw e;
                this.sendPause.begin(env, e);
                sends = false;
                paused = true;
            }
        };

        this.set({ activity: 'sending' });
        await hand(() => push.contents());

        const newsAreDue = manual || this.newsAreDue();
        const filesFirst = newsAreDue && (await filesGoFirst(vault));
        const { manual: isPressed } = await conditions();
        // Records do not wait until the server can tell news again, or until this device can take them in. Nor do
        // large files wait on a line that loses the news, once small files went first or when somebody presses
        // "Send now": some of them go only then.
        const endsAll = (e: unknown) =>
            isCode(e, ...nothingGoes) && !((filesFirst || isPressed) && isCode(e, 'no_connection'));
        const getNews = async () => {
            this.set({ activity: 'receiving' });
            // Also when they were only due. Until they have come, nothing else may be a reason to try again.
            this.newsWanted = true;
            const further = () => {
                progress();
                this.newsPause.progress();
            };
            try {
                if (!(await accepted(() => this.news({ ...common, progress: further })))) this.newsAreDone();
            } catch (e) {
                if (endsAll(e)) throw e;
                this.newsPause.begin(env, e);
            }
        };
        const sendSmall = () => {
            this.set({ activity: 'sending' });
            return hand(() => push.files('small_file'));
        };
        if (filesFirst) await sendSmall();
        if (newsAreDue) await getNews();
        const welcome = !refusal && !(await vault.personRow()).refused;

        if (!filesFirst) await sendSmall();
        makesWay = true;
        const receive = () => {
            this.set({ activity: 'receiving' });
            return vault.unlocked && welcome ? download(common) : undefined;
        };
        // On a fair connection only one large file gets a piece at a time, so both ways take turns.
        let got = pace.trickled === 'up' ? await receive() : undefined;
        this.set({ activity: 'sending' });
        await hand(() => push.files('large_file'));
        if (sends) this.sendPause.end();
        const sent = await push.outcome();
        got ??= await receive();
        // Some forms want no copy of a record kept once it is sent.
        if (sent.settled > 0) await ifRoom(vault.records.purge());
        // The form that names the file has probably changed since the last page.
        const outdated = got?.outdated === true;
        if (outdated) this.newsWanted = true;

        // The office hears of records that have to wait here, too.
        const toTell = manual || paused || sent.settled > 0;
        if (this.reportPause.until <= env.now()) await accepted(() => ifRoom(this.report(toTell)));
        if (refusal) await ifRoom(this.noteRefused(refusal.code as PersonRow['refused']));
        // Nothing is taken from this device at all, so there is no hurry.
        if (turnedAway) throw refusal;
        const fault = this.sendPause.fault ?? this.newsPause.fault;
        if (welcome && !refusal && !fault) {
            const now = env.now();
            await ifRoom(vault.db.write(['meta'], (tx) => putMeta(tx.objectStore('meta'), 'lastSync', now)));
        }
        const error = refusal ?? fault ?? sent.error ?? got?.error;
        this.set({ error: error ? codeOf(error) : null, clockSkewMs: client.clockSkew ?? null });
        return {
            ...sent,
            trickling: got?.trickling || sent.trickling,
            again: sent.unblocked || outdated || newsFirst(),
        };
    }

    /**
     * Fetches what changed on the server, and does what it asks. While the store is locked it only
     * looks for orders.
     */
    private async news(c: PullContext): Promise<void> {
        const { vault } = this;
        const { records, library, rows } = vault;
        let orders: Order[] | null;
        let fault: DeviceError | undefined;
        try {
            orders = vault.unlocked ? await pull(c) : await lookForOrders(c);
        } catch (e) {
            if (!vault.unlocked || !isOwnFault(e)) throw e;
            // An order is obeyed also when nothing else of the news can be stored.
            orders = await lookForOrders(c);
            fault = e;
        }
        if (!orders) return;
        // The server answered, so whatever it had against this device is settled.
        if ((await vault.personRow()).refused) await this.noteRefused('');
        if (await mustWipe(vault)) await wipe(vault);
        else {
            if (vault.unlocked && !fault) {
                const steps = [
                    () => records.noteReviews(),
                    () => library.tidy(),
                    () => rows.tidy(),
                    () => reform(vault),
                ];
                fault = await each(steps, (step) => step());
            }
            // Last, because one of the orders may lock the store.
            await obey(vault, orders, { client: this.about() });
        }
        if (fault) throw fault;
        this.newsAreDone();
    }

    /** The news are old enough to be asked for again. */
    private newsMayCome(): boolean {
        return this.newsCame + checkEveryMs <= this.vault.env.now();
    }

    private newsAreDue(): boolean {
        return this.newsPause.until <= this.vault.env.now() && (this.newsWanted || this.newsMayCome());
    }

    /** When the app looks for news although nothing else is to be done: as often as the person wants. */
    private async newsAgainAt(): Promise<number> {
        return this.newsCame + Math.max(checkEveryMs, await this.vault.newsEvery());
    }

    private newsAreDone(): void {
        this.newsWanted = false;
        this.newsCame = this.vault.env.now();
        this.newsPause.end();
    }

    /**
     * Checks in when there is something to tell, and once an hour. When the server cannot take that, it is
     * for a later exchange: none of the person's work depends on it.
     */
    private async report(news: boolean): Promise<void> {
        const { vault, client, reportPause } = this;
        const { reports, last } = await vault.db.read(['meta'], async (tx) => ({
            reports: (await getMeta(tx.objectStore('meta'), 'reports')) ?? [],
            last: (await getMeta(tx.objectStore('meta'), 'lastCheckIn')) ?? 0,
        }));
        const missed = reportPause.fault !== undefined;
        if (!news && !missed && reports.length === 0 && vault.env.now() - last <= hour) return;
        try {
            await checkIn(vault, client, this.about());
            reportPause.end();
        } catch (e) {
            if (!takesNone(e) && !concernsRequest(e)) throw e;
            reportPause.begin(vault.env, e);
        }
    }

    /** True for a store that was only an outbox and has handed in everything, its reports as well. */
    private async isOver(): Promise<boolean> {
        if ((await this.vault.personRow()).wrapping) return false;
        return this.vault.db.read(['outbox', 'meta'], async (tx) => {
            const reports = (await getMeta(tx.objectStore('meta'), 'reports')) ?? [];
            return reports.length === 0 && (await tx.objectStore('outbox').count()) === 0;
        });
    }

    // ---- State ----

    private set(change: Partial<SyncState>): void {
        const names = Object.keys(change) as (keyof SyncState)[];
        if (names.every((n) => change[n] === this.current[n])) return;
        this.current = { ...this.current, ...change };
        for (const fn of this.listeners) fn(this.current);
    }

    /** Reads the counts from the store. Many changes in a row cause one or two reads, not many. */
    private refresh(): Promise<void> {
        this.refreshAgain = true;
        this.refreshing ??= (async () => {
            try {
                while (this.refreshAgain) {
                    this.refreshAgain = false;
                    await this.readState();
                }
            } catch {
                // The store is being deleted or cannot be read; whoever uses it next reports that.
            } finally {
                this.refreshing = undefined;
            }
        })();
        return this.refreshing;
    }

    private async readState(): Promise<void> {
        const { vault } = this;
        const { outbox, finished, drafts, lastSync } = await vault.db.read(
            ['outbox', 'records', 'meta'],
            async (tx) => ({
                outbox: (await tx.objectStore('outbox').getAll()).filter(isUnsent),
                finished: await tx.objectStore('records').index('state').getAllKeys('final'),
                drafts: await tx.objectStore('records').index('state').count('draft'),
                lastSync: (await getMeta(tx.objectStore('meta'), 'lastSync')) ?? 0,
            }),
        );
        const now = vault.env.now();
        // While something waits to be sent, that news wait as well is no reason why it does.
        const news = this.newsWanted && outbox.length === 0 ? this.newsPause.until : 0;
        const resumeAt = Math.max(this.pause.until, this.sendPause.until, news);
        const person = await vault.personRow();
        const counted = outbox.filter((p) => !p.recordIn || p.state === 'attention');
        this.set({
            formFilesMissing: 0,
            formFilesLarge: false,
            ...(vault.unlocked && (await this.readOpenState())),
            locked: !vault.unlocked,
            // The store of an earlier enrolment may hand some in for this one. They count only here.
            unsent: new Set([...finished, ...counted.map((p) => p.record)]).size,
            attention: outbox.filter((p) => p.state === 'attention').length,
            drafts,
            progress: new Map(outbox.map((p) => [p.record, progressOf(p, this.sending.includes(p.id))])),
            filesHeld: await this.holdsFiles(),
            lastSync,
            lastContact: person.lastPull && (await vault.lastHeard()),
            nextTry: resumeAt > now ? resumeAt : 0,
            offlineTooLong: await vault.offlineTooLong(),
            refused: person.refused,
            movedTo: movedTo(person),
        });
    }

    /** What can be known only while the store is open. */
    private async readOpenState(): Promise<Partial<SyncState>> {
        const { records, library } = this.vault;
        const changed = (await library.forms())
            .filter((f) => f.sealingQuestion === 'keys' || f.sealingQuestion === 'opened')
            .map((f) => f.id);
        const same = changed.join() === this.current.keysChanged.join();
        const missing = await library.missingFiles();
        return {
            formFilesMissing: missing.length,
            formFilesLarge: areLarge(missing.map((f) => f.size)),
            updateNeeded: await records.appTooOld(),
            keysChanged: same ? this.current.keysChanged : changed,
        };
    }
}

/** Answers with which the server cuts off this device or its person. */
const cutOff: DeviceErrorCode[] = ['unknown_device', 'device_revoked', 'account_disabled'];

/** Faults of news that end the whole run: nothing else would get through, or the store has been locked. */
const nothingGoes: DeviceErrorCode[] = [
    'locked',
    'no_connection',
    'busy',
    'unknown_device',
    'bad_signature',
    'nonce_expired',
];

const progressOf = (p: PackageRow, sending: boolean): RecordProgress => ({
    state: sending ? 'sending' : p.state === 'attention' ? 'attention' : 'waiting',
    sent: p.parts.reduce((n, part) => n + part.have, 0),
    size: p.parts.reduce((n, part) => n + part.size, 0),
    reason: p.reason,
    nextAt: p.nextAt,
    byHand: !p.auto,
    // While the content is missing, that goes first and waits for no other network.
    largeOnly:
        isThere(p.parts[0]) && areLarge(p.parts.filter((part) => !isThere(part)).map((part) => part.size)),
});

const isThere = (part?: Part) => part?.have === part?.size;
