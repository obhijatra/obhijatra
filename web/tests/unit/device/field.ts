// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Someone at work: a server, a tab with the app in it, and shorthands for what a person does.
import { Device, type Sealing, type SyncEngine } from '@/device';
import { readLink } from '@/device/sync/link';
import { FakeServer, connect, respond } from './server';
import { cheap, goodPin } from './shared/place';
import { type Tab, World } from './world';

export type Net = World['network'];

export class Field {
    tab: Tab;
    device: Device;
    engine!: SyncEngine;
    person = '';

    private constructor(
        readonly world: World,
        readonly server: FakeServer,
    ) {
        this.tab = world.tab();
        this.device = this.open(this.tab);
    }

    /** A server and a device that has not joined it. */
    static async empty(): Promise<Field> {
        const world = new World();
        const server = await FakeServer.start(world);
        connect(world, server);
        return new Field(world, server);
    }

    /** A device whose person has joined the server and has one form. */
    static async ready(
        prepare: (server: FakeServer) => void = (s) => void s.addForm('form-1'),
    ): Promise<Field> {
        const f = await Field.empty();
        prepare(f.server);
        await f.join();
        return f;
    }

    open(tab: Tab): Device {
        const options = { version: '0.1.0', language: () => 'bn', env: tab, pinCost: cheap };
        let device!: Device;
        void tab.run(async () => (device = new Device(options)));
        return device;
    }

    do<T>(work: () => Promise<T>): Promise<T> {
        return this.tab.do(work);
    }

    async join(account?: string): Promise<void> {
        const link = readLink(this.server.link(this.server.newCode(account)));
        await this.do(async () => {
            const { id } = await this.device.enrol(link);
            this.engine = await this.device.createVault(id, goodPin);
        });
        this.person = this.engine.vault.person;
        await this.sync();
    }

    newTab(): void {
        this.tab.kill();
        this.tab = this.world.tab();
        this.device = this.open(this.tab);
    }

    /** The tab is closed, and the app opened again. */
    async reopen(o: { unlock: boolean }): Promise<void> {
        this.newTab();
        await this.do(async () => {
            await this.device.start();
            this.engine = await this.device.engine(this.person);
            if (o.unlock) await this.engine.vault.unlock(goodPin);
        });
    }

    /** "Send now", until it is done. */
    sync(): Promise<unknown> {
        return this.do(() => this.engine.sendNow({ overMobileData: true }));
    }

    get vault() {
        return this.engine.vault;
    }

    get state() {
        return this.engine.state;
    }

    /** The person has compared the keys of a form with their holder. */
    async accept(form = 'form-1'): Promise<void> {
        await this.do(async () => {
            const { library } = this.vault;
            await library.acceptSealing(form, (await library.form(form))?.sealingChange as Sealing);
        });
        await this.world.quiet();
    }

    async draft(
        more: {
            form?: string;
            version?: string;
            /** The answers, or how to write them for this record's ID. */
            xml?: string | ((instance: string) => string);
            files?: Record<string, Uint8Array | string>;
            corrects?: string;
        } = {},
    ) {
        const { form = 'form-1', files = {}, xml = '<data><name>Rahima</name></data>', corrects } = more;
        const instance = `uuid:${crypto.randomUUID()}`;
        const text = typeof xml === 'string' ? xml : xml(instance);
        const id = await this.do(async () => {
            const id = await this.vault.records.create({
                form,
                version: more.version ?? `${form}-v1`,
                instance,
                xml: text,
                title: 'Rahima',
                ...(corrects !== undefined && { corrects }),
            });
            for (const [name, data] of Object.entries(files)) {
                await this.vault.files.add(id, name, 'image/jpeg', new Blob([data as never]));
            }
            return id;
        });
        return { id, instance };
    }

    /** A finished record. The connection may already be sending it. */
    async record(more: Parameters<Field['draft']>[0] = {}) {
        const r = await this.draft(more);
        await this.do(() => this.engine.finalise(r.id));
        return r;
    }

    /** Puts something between the tab and the server. */
    between(change: (next: Net) => Net): void {
        this.world.network = change(this.world.network);
    }

    /** Takes everything between them away again. */
    direct(): void {
        connect(this.world, this.server);
    }

    /** Makes the connection so good that everything may be sent. */
    async fast(): Promise<void> {
        const { monitor } = this.engine as unknown as {
            monitor: { transfer(at: number, b: number, ms: number): void };
        };
        for (let i = 0; i < 2; i++) monitor.transfer(this.world.now, 4 << 20, 4000);
        await this.world.quiet();
    }

    states = async () =>
        (await this.do(() => this.vault.records.list('draft', 'final', 'sent'))).map((r) => r.state);
}

export const noNetwork: Net = () => Promise.reject(new TypeError('Failed to fetch'));

/** An answer that a server may give at any time. */
export const answer = (status: number, body: unknown = {}, headers: Record<string, string> = {}) =>
    respond({ status, body: typeof body === 'string' ? body : JSON.stringify(body), headers });

/** Changes requests to paths that begin with this. */
export const at =
    (method: string, path: string, change: (next: Net) => Net) =>
    (next: Net): Net => {
        const changed = change(next);
        return (tab, url, init) => {
            const here = init.method === method && new URL(url).pathname.startsWith(`/osp/v1${path}`);
            return (here ? changed : next)(tab, url, init);
        };
    };

/** Does the change to the first few requests only. */
export const times = (n: number, change: (next: Net) => Net) => {
    let left = n;
    return (next: Net): Net => {
        const changed = change(next);
        return (...args) => (left-- > 0 ? changed : next)(...args);
    };
};

/** The server does its work, and the answer gets lost. */
export const loseAnswer =
    (next: Net): Net =>
    async (...args) => {
        await next(...args);
        throw new TypeError('connection reset');
    };
