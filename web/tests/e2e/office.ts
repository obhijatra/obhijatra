// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The real server with a project in it, and a bad connection in front of it.
import { type ChildProcess, execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { type IncomingMessage, type Server, type ServerResponse, createServer, request } from 'node:http';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { extname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

type Json = Record<string, unknown>;
/** Something that belongs to a form: a list of the project, or a file with this content. */
type FormFile = { name: string; list?: string; content?: string | Uint8Array };

const here = (path: string) => fileURLToPath(new URL(path, import.meta.url));

/** The server program: the one in OBHIJATRA_BIN, or one that is built from server/ now. */
export function program(folder: string): string {
    // The tests of the website build one too, and say where it is.
    const ready = process.env.OBHIJATRA_BIN ?? process.env.OBHIJATRA_E2E_SERVER;
    if (ready) return ready;
    const out = join(folder, 'obhijatra');
    execFileSync('go', ['build', '-o', out, './cmd/obhijatra'], {
        cwd: here('../../../server'),
        stdio: 'inherit',
    });
    return out;
}

/** What the connection does with a request to the server. */
type Fate = 'passes' | 'is cut' | 'gets no answer';

/**
 * Stands between a device and the server and passes on what they say. With a folder of pages it serves
 * those instead of the website of the server.
 */
export class Road {
    /** False when there is no connection at all. */
    open = true;
    private isBad = false;
    private asked = 0;
    /** What became of the requests to the server. */
    readonly happened: Record<Fate, number> = { passes: 0, 'is cut': 0, 'gets no answer': 0 };
    /** Bytes that devices have sent. */
    sent = 0;
    server = '';
    private policy = '';
    /** Changes a file of the website on its way, for example into that of a newer version. */
    change: ((path: string, file: string) => string) | undefined;
    /** Is told what the server answers to devices. Of the browser one cannot always learn it: it may have let go of it. */
    hears: ((path: string, answer: string) => void) | undefined;

    private constructor(
        private readonly http: Server,
        private readonly pages: string | undefined,
    ) {}

    static async start(pages?: string): Promise<Road> {
        // A device may give a request up itself, for example when its page is closed.
        const http = createServer((req, res) => void road.take(req, res).catch(() => req.socket.destroy()));
        const road = new Road(http, pages);
        await new Promise<void>((done) => http.listen(0, '127.0.0.1', done));
        return road;
    }

    get url(): string {
        return `http://localhost:${(this.http.address() as AddressInfo).port}`;
    }

    /**
     * Four of ten requests get lost, half-way there or on the way back: seemingly at random, but
     * the same ones in every run.
     */
    bad(on: boolean): void {
        this.isBad = on;
        this.asked = 0;
    }

    private fate(): Fate {
        const [dice = 0] = createHash('sha256').update(`request ${this.asked++}`).digest();
        if (!this.isBad || dice % 10 > 3) return 'passes';
        return dice % 2 === 0 ? 'is cut' : 'gets no answer';
    }

    /** Pages run under the same rules as those of the website. */
    async learnPolicy(): Promise<void> {
        const answer = await fetch(`${this.server}/collect/`);
        this.policy = answer.headers.get('Content-Security-Policy') ?? '';
        if (!this.policy.includes('script-src')) throw new Error('The server sends no rules for its pages');
    }

    private async take(req: IncomingMessage, res: ServerResponse): Promise<void> {
        const path = req.url ?? '/';
        const talk = path.startsWith('/osp/');
        if (this.pages !== undefined && !talk) return this.page(this.pages, path, res);
        if (!this.open) return void req.socket.destroy();
        const parts: Buffer[] = [];
        for await (const part of req) parts.push(part as Buffer);
        const body = Buffer.concat(parts);
        const fate = !talk || path === '/osp/v1/hello' ? 'passes' : this.fate();
        this.happened[fate]++;
        this.sent += body.length;
        const { host: _, 'accept-encoding': _packed, ...headers } = req.headers;
        // What the browser has from before is not what it would get now.
        if (this.change) delete headers['if-none-match'];
        const on = request(`${this.server}${path}`, { method: req.method, headers });
        on.on('error', () => req.socket.destroy());
        if (fate === 'is cut') {
            on.write(body.subarray(0, body.length / 2), () => {
                on.destroy();
                req.socket.destroy();
            });
            return;
        }
        on.on('response', (answer) => {
            if (fate === 'gets no answer') {
                answer.resume().on('end', () => req.socket.destroy());
                return;
            }
            const { change } = this;
            if (change && !talk && /javascript|html/.test(String(answer.headers['content-type']))) {
                const file: Buffer[] = [];
                answer
                    .on('data', (part: Buffer) => file.push(part))
                    .on('end', () => {
                        const { 'content-length': _length, etag: _etag, ...rest } = answer.headers;
                        res.writeHead(answer.statusCode ?? 502, rest);
                        res.end(change(path, Buffer.concat(file).toString('utf8')));
                    });
                return;
            }
            const { hears } = this;
            if (hears && talk && answer.statusCode === 200) {
                const said: Buffer[] = [];
                answer.on('data', (part: Buffer) => said.push(part));
                answer.on('end', () => hears(path, Buffer.concat(said).toString('utf8')));
            }
            res.writeHead(answer.statusCode ?? 502, answer.headers);
            answer.pipe(res);
        });
        on.end(body);
    }

    private page(pages: string, path: string, res: ServerResponse): void {
        const types: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript' };
        const file = path === '/' ? '/index.html' : path;
        try {
            const bytes = readFileSync(join(pages, file));
            res.writeHead(200, {
                'Content-Type': types[extname(file)] ?? 'application/octet-stream',
                'Content-Security-Policy': this.policy,
            });
            res.end(bytes);
        } catch {
            res.writeHead(404).end();
        }
    }

    stop(): void {
        this.http.close();
        this.http.closeAllConnections();
    }
}

/** The office: a server of its own with an empty database, and its owner at a desk. */
export class Office {
    log = '';
    private cookie = '';
    project = '';

    private run!: ChildProcess;
    private keepFree: string[] = [];

    private constructor(
        private readonly bin: string,
        private readonly folder: string,
        readonly road: Road,
    ) {}

    static async open(bin: string, folder: string, road: Road): Promise<Office> {
        const office = new Office(bin, mkdtempSync(join(folder, 'office-')), road);
        await office.start();
        await road.learnPolicy();
        await office.call('POST /setup', {
            code: await office.said(/code=([A-Z0-9]{5}-[A-Z0-9]{5})/),
            name: 'Selina Parvin',
            email: 'selina@example.org',
            password: 'river boat lantern 47',
            organisation: 'Gaibandha field office',
            language: 'en',
        });
        const project = { name: 'Trees', description: '', colour: 'teal' };
        office.project = (await office.call('POST /projects', project)).id as string;
        return office;
    }

    private async start(): Promise<void> {
        const at = (name: string) => join(this.folder, name);
        const files = ['--data', at('data'), '--keys', at('keys.json')];
        const where = ['serve', '--listen', '127.0.0.1:0', '--url', this.road.url];
        this.log = '';
        const args = [...where, ...files, ...this.keepFree];
        this.run = spawn(this.bin, args, { stdio: ['ignore', 'ignore', 'pipe'] });
        this.run.stderr?.setEncoding('utf8').on('data', (text: string) => (this.log += text));
        this.road.server = await this.said(/ready address=(\S+)/);
    }

    async signIn(): Promise<void> {
        await this.call('POST /login', { email: 'selina@example.org', password: 'river boat lantern 47' });
    }

    /** Runs one of the program's other commands beside the server, and gives what it says. */
    command(...args: string[]): string {
        const at = (name: string) => join(this.folder, name);
        const files = ['--data', at('data'), '--keys', at('keys.json')];
        return execFileSync(this.bin, [...args, ...files], { encoding: 'utf8', stdio: 'pipe' });
    }

    private async stop(): Promise<void> {
        const gone = new Promise((done) => this.run.once('exit', done));
        this.run.kill('SIGTERM');
        await gone;
    }

    async close(): Promise<void> {
        await this.stop();
        this.road.stop();
    }

    /** Starts the server again as if its disk were full, or with room as before. */
    async diskFull(full: boolean): Promise<void> {
        await this.stop();
        this.keepFree = full ? ['--keep-free', '1000000000'] : [];
        await this.start();
    }

    /** Copies everything the server has. */
    async backUp(): Promise<void> {
        await this.stop();
        cpSync(join(this.folder, 'data'), join(this.folder, 'copy'), { recursive: true });
        await this.start();
    }

    /** Sets the server up again from the copy: it knows nothing of what happened since. */
    async restore(): Promise<void> {
        await this.stop();
        rmSync(join(this.folder, 'data'), { recursive: true });
        cpSync(join(this.folder, 'copy'), join(this.folder, 'data'), { recursive: true });
        await this.start();
    }

    /** Waits until the server has written this in its log, and gives the first group. */
    private async said(what: RegExp): Promise<string> {
        for (let i = 0; i < 400; i++) {
            const found = what.exec(this.log)?.[1];
            if (found) return found;
            if (this.run.exitCode !== null) break;
            await new Promise((r) => setTimeout(r, 50));
        }
        throw new Error(`The server did not say ${what}`);
    }

    async call(route: string, body?: unknown): Promise<Json> {
        const answer = await this.fetch(route, body === undefined ? undefined : JSON.stringify(body), {
            'Content-Type': 'application/json',
        });
        return answer.status === 204 ? {} : ((await answer.json()) as Json);
    }

    async fetch(route: string, body?: string | Uint8Array, headers: Record<string, string> = {}) {
        const [method = '', path = ''] = route.split(' ');
        const answer = await fetch(`${this.road.server}/api/v1${path}`, {
            method,
            headers: { 'X-Obhijatra': '1', Cookie: this.cookie, ...headers },
            ...(body !== undefined && { body: body as BodyInit }),
        });
        if (!answer.ok) throw new Error(`${route}: ${answer.status} ${await answer.text()}`);
        const [cookie] = answer.headers.getSetCookie();
        if (cookie) this.cookie = cookie.split(';')[0] as string;
        return answer;
    }

    async list(name: string, properties: string[]): Promise<string> {
        const settings = {
            access: 'all',
            property: '',
            person_property: '',
            approval: false,
            conflicts: 'newest',
        };
        const list = { name, title: name, properties, settings };
        return (await this.call(`POST /projects/${this.project}/lists`, list)).id as string;
    }

    /** Makes a form of a file in conformance/forms or here, and publishes it. */
    async form(name: string, xform: string, files: FormFile[] = []): Promise<string> {
        const sha256 = await this.upload(xform);
        const parts = [];
        for (const { content, ...file } of files)
            parts.push(content === undefined ? file : { ...file, sha256: await this.upload(content) });
        const converter = { name: 'by hand', version: '1', warnings: [] };
        const draft = { base: 0, xform: sha256, converter, files: parts, notes: '' };
        const { id } = await this.call(`POST /projects/${this.project}/forms`, { name, draft });
        const saved = (await this.call(`GET /forms/${id}/draft`)).draft as { version: { saved_at: number } };
        const accept = { accept_warnings: true, accept_dangers: true };
        await this.call(`POST /forms/${id}/publish`, { base: saved.version.saved_at, notes: '', ...accept });
        return id as string;
    }

    private async upload(content: string | Uint8Array): Promise<string> {
        const answer = await this.fetch(`POST /projects/${this.project}/uploads`, content);
        return ((await answer.json()) as Json).sha256 as string;
    }

    /** Adds a collector and gives the code with which one device can join. */
    async collector(name: string): Promise<{ person: string; code: string; url: string }> {
        const roles = [{ role: 'collector', rows: { kind: 'all' } }];
        const more = { name, email: '', language: 'bn', properties: {}, roles };
        const { id } = await this.call(`POST /projects/${this.project}/team`, more);
        return { person: id as string, ...(await this.newCode(id as string)) };
    }

    /** A code for one more device of this person, and the same as a link with the fingerprint in it. */
    async newCode(person: string): Promise<{ code: string; url: string }> {
        const path = `/projects/${this.project}/team/${person}/enrolment`;
        return (await this.call(`POST ${path}`, { hours: 24 })) as { code: string; url: string };
    }

    /** Saves a form, or its `encryption` or `people`, over what is there now. */
    async change(form: string, part: '' | '/encryption' | '/people', body: Json): Promise<void> {
        const now = await this.call(`GET /forms/${form}${part === '/people' ? part : ''}`);
        await this.call(`PUT /forms/${form}${part}`, { ...body, revision: now.revision });
    }

    /** Changes some of the rules that every device of the site follows. */
    async rules(policy: Json): Promise<void> {
        const now = await this.call('GET /settings');
        await this.call('PUT /settings', { ...now, policy: { ...(now.policy as Json), ...policy } });
    }

    /** The path of the only device of the project, for calls about it. */
    async device(): Promise<string> {
        const { devices } = await this.call(`GET /projects/${this.project}/devices`);
        return `/projects/${this.project}/devices/${(devices as { id: string }[])[0]?.id}`;
    }

    async records(form: string, more: Json = {}): Promise<Json[]> {
        return (await this.call(`POST /forms/${form}/submissions/query`, { records: more })).rows as Json[];
    }

    async rows(list: string): Promise<Json[]> {
        return (await this.call(`GET /lists/${list}/rows`)).rows as Json[];
    }
}

/** A folder for one run, and how to throw it away. */
export function workshop(): { folder: string; clear(): void } {
    const folder = mkdtempSync(join(tmpdir(), 'obhijatra-device-'));
    return { folder, clear: () => rmSync(folder, { recursive: true, force: true }) };
}

export const conformanceForm = (name: string) =>
    readFileSync(here(`../../../conformance/forms/${name}.xml`), 'utf8');
