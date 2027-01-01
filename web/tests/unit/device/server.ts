// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A small server that follows contracts/osp-v1.md to the letter. It shares no code with the app
// except the age library: signatures and hashes are checked with Node's own cryptography.
import {
    type KeyObject,
    createHash,
    createPrivateKey,
    createPublicKey,
    generateKeyPairSync,
    randomBytes,
    randomUUID,
    sign as signBytes,
    verify as verifyBytes,
} from 'node:crypto';
import { Decrypter, generateHybridIdentity, identityToRecipient } from 'age-encryption';
import type { World } from './world';

type Json = Record<string, unknown>;

export const sha256 = (b: Uint8Array | string) => createHash('sha256').update(b).digest('hex');
const sha256b64 = (b: Uint8Array | string) => createHash('sha256').update(b).digest('base64url');
const kidOf = (k: Json) => sha256b64(`{"crv":"${k.crv}","kty":"${k.kty}","x":"${k.x}","y":"${k.y}"}`);

const nonceLife = 10 * 60_000;

export class TestKey {
    private constructor(private readonly key: KeyObject) {}

    static make = () => new TestKey(generateKeyPairSync('ec', { namedCurve: 'P-256' }).privateKey);
    static from = (jwk: Json) => new TestKey(createPrivateKey({ key: jwk as never, format: 'jwk' }));

    get jwk(): Json {
        const { kty, crv, x, y } = createPublicKey(this.key).export({ format: 'jwk' });
        return { kty, crv, x, y };
    }

    get kid(): string {
        return kidOf(this.jwk);
    }

    sign(kind: string, payload: object | string): string {
        const head = { alg: 'ES256', kid: this.kid, typ: `obhijatra-${kind}+jws` };
        const body = typeof payload === 'string' ? payload : JSON.stringify(payload);
        const signed = `${b64(JSON.stringify(head))}.${b64(body)}`;
        const sig = signBytes('sha256', Buffer.from(signed), { key: this.key, dsaEncoding: 'ieee-p1363' });
        return `${signed}.${sig.toString('base64url')}`;
    }
}

const b64 = (s: string) => Buffer.from(s).toString('base64url');

/** Checks a message as the server would. Returns null if anything is wrong. */
export function check(message: string, kind: string, jwk: Json): Json | null {
    const [head, body, sig] = message.split('.');
    if (!head || !body || !sig) return null;
    const h = JSON.parse(Buffer.from(head, 'base64url').toString()) as Json;
    if (h.alg !== 'ES256' || h.typ !== `obhijatra-${kind}+jws` || h.kid !== kidOf(jwk)) return null;
    const key = createPublicKey({ key: jwk as never, format: 'jwk' });
    const good = verifyBytes(
        'sha256',
        Buffer.from(`${head}.${body}`),
        { key, dsaEncoding: 'ieee-p1363' },
        Buffer.from(sig, 'base64url'),
    );
    return good ? (JSON.parse(Buffer.from(body, 'base64url').toString()) as Json) : null;
}

const claimedKid = (message: string) =>
    (JSON.parse(Buffer.from(message.split('.')[0] ?? '', 'base64url').toString()) as Json).kid as string;

/** The hash of a signed message: without its signature, which can be written in two ways. */
export const signedHash = (message: string) => sha256(message.slice(0, message.lastIndexOf('.')));

interface ServerDevice {
    id: string;
    account: string;
    request: Json;
    record: Json;
    status: 'active' | 'device_revoked' | 'account_disabled';
    /** A stolen phone: its records are refused as well. */
    refused: boolean;
    /** The number and the hash of its last package, to check the chain. */
    seqs: number[];
    last: string;
    checkins: Json[];
}

interface Blob {
    size: number;
    bytes: Buffer;
}

interface ServerPackage {
    manifest: string;
    payload: Json;
    device: string;
    blobs: Map<string, Blob>;
    receipt?: string;
}

export interface Received {
    form: string;
    instance: string;
    replaces?: string;
    xml: string;
    /** A file that came with an earlier revision has no bytes until take() fills them in. */
    files: { name: string; type: string; sha256: string; bytes: Buffer; from?: string }[];
    device: string;
    client: Json;
}

interface Change {
    seq: number;
    kind: string;
    id: string;
    op: 'put' | 'delete';
    data?: Json;
    /** Whose it is; everybody gets what belongs to nobody. */
    account?: string | undefined;
}

interface Reply {
    status: number;
    headers?: Record<string, string>;
    body?: Buffer | string;
}

export class FakeServer {
    readonly id = randomUUID();
    key = TestKey.make();
    identity = '';
    recipient = '';
    readonly devices = new Map<string, ServerDevice>();
    readonly packages = new Map<string, ServerPackage>();
    readonly records = new Map<string, Received>();
    readonly files = new Map<string, Buffer>();
    /** How often each new instance was stored. Anything but 1 is a fault. */
    readonly stored: string[] = [];
    /** Refuses records with a final, signed answer. */
    reject: (manifest: Json) => string | undefined = () => undefined;
    quarantine: (manifest: Json) => string | undefined = () => undefined;
    /** Packages it cannot deal with now, although nothing is wrong with them. */
    fail: (manifest: Json) => string | undefined = () => undefined;
    /** So many news at most go into one page, whatever a device asks for. */
    largestPage = Number.POSITIVE_INFINITY;
    /** Whether the changes of lists in a record have been dealt with. */
    lists: (r: Received) => 'waiting' | 'done' = () => 'done';
    /** Counts requests by "METHOD /path". */
    readonly log: string[] = [];

    /** The key that will take the place of the one it signs with now. */
    nextKey: TestKey | undefined;
    /** The administrator has set an address. */
    announces = true;
    /** The keys it can open records with, those of its newest descriptor. */
    seal: string[] = [];

    private readonly codes = new Map<string, { account: string; name: string; device?: string }>();
    private readonly commands = new Map<string, { data: Json; device?: string | undefined }>();
    /** Devices that have reported that they are wiped. */
    private readonly wiped = new Set<string>();
    /** Every form and version that this server has published. */
    private readonly published = new Set<string>();
    private readonly nonces = new Map<string, number>();
    private readonly used = new Set<string>();
    private readonly changes = new Map<string, Change>();
    private seq = 0;
    private epoch = 1;

    constructor(
        private readonly world: { now: number },
        public url: string,
    ) {}

    /** How far the server's clock is ahead of the device's. */
    ahead = 0;

    get now(): number {
        return this.world.now + this.ahead;
    }

    static async start(world: { now: number }, url = 'https://survey.example.org'): Promise<FakeServer> {
        const s = new FakeServer(world, url);
        s.identity = await generateHybridIdentity();
        s.recipient = await identityToRecipient(s.identity);
        s.seal = [s.recipient];
        s.describe();
        return s;
    }

    /** Sends every device the site item, with a new descriptor and perhaps another policy. */
    describe(policy: Json = {}): void {
        this.put('site', this.id, {
            name: 'Test Organisation',
            languages: ['en', 'bn'],
            policy: {
                pin_min: 6,
                lock_after_s: 900,
                max_offline_days: 30,
                media_network: 'any',
                max_file_bytes: 499 << 20,
                min_app: '0.1.0',
                ...policy,
            },
            descriptor: this.descriptor(),
        });
    }

    descriptor(more: Json = {}): string {
        return this.key.sign('site', {
            v: 1,
            id: this.id,
            name: 'Test Organisation',
            ...(this.announces && { url: this.url }),
            jwk: this.key.jwk,
            ...(this.nextKey && { next_jwk: this.nextKey.jwk }),
            seal: this.seal,
            iat: this.now,
            ...more,
        });
    }

    // ---- What an administrator does ----

    newCode(account: string = randomUUID(), name = 'Test Collector'): string {
        const alphabet = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';
        const code = [...randomBytes(10)].map((b) => alphabet[b % 32]).join('');
        this.codes.set(code, { account, name });
        return code;
    }

    link(code: string): string {
        return `${this.url}/collect/#e=${code}.${this.key.kid}`;
    }

    put(kind: string, id: string, data: Json, account?: string): void {
        if (kind === 'form') this.published.add(`${id}|${data.version_id}`);
        this.changes.set(`${kind}|${id}`, { seq: ++this.seq, kind, id, op: 'put', data, account });
    }

    delete(kind: string, id: string): void {
        const { account } = this.changes.get(`${kind}|${id}`) ?? {};
        this.changes.set(`${kind}|${id}`, { seq: ++this.seq, kind, id, op: 'delete', account });
    }

    /** Gives an order to one device or to all. It is on each page until a device has reported on it. */
    order(id: string, data: Json, device?: string): void {
        this.commands.set(id, { data, device });
    }

    /** The ID of the item that tells a person about a record, the same for all its revisions. */
    itemOf(instance: string): string {
        let first = instance;
        for (let r = this.records.get(first); r?.replaces; r = this.records.get(first)) first = r.replaces;
        return `record-${first}`;
    }

    /** Tells the person what became of a record. */
    review(instance: string, state: string, more: Json = {}): void {
        const id = this.itemOf(instance);
        const now = this.changes.get(`submission|${id}`);
        const data = { ...now?.data, instance, state, note: '', may_edit: false, ...more };
        this.put('submission', id, data, now?.account);
    }

    /** Tells the person's devices about a record that has arrived. */
    private tell(r: Received, account: string, held: boolean): void {
        const id = this.itemOf(r.instance);
        const now = this.changes.get(`submission|${id}`)?.data;
        // A revision that was put aside does not count, so the item goes on naming the one before it.
        const counts =
            held && now ? now : { instance: r.instance, form: r.form, state: 'received', note: '' };
        const settings = this.changes.get(`form|${r.form}`)?.data?.settings as Json | undefined;
        const data = {
            may_edit: settings?.allow_edit_sent === true,
            ...counts,
            revision: ((now?.revision as number | undefined) ?? 0) + 1,
            lists: this.lists(r),
        };
        this.put('submission', id, data, account);
    }

    /** The server was set up again from a backup in which it knew no device, no record and perhaps no form. */
    restore(o: { forms: boolean }): void {
        for (const all of [this.devices, this.packages, this.records]) all.clear();
        if (!o.forms) this.published.clear();
        this.startAgain((c) => c.kind === 'submission' || (!o.forms && c.kind === 'form'));
    }

    revoke(status: ServerDevice['status'] = 'device_revoked', refused = false): void {
        for (const d of this.devices.values()) Object.assign(d, { status, refused });
    }

    /** The rights of all devices changed so much that they begin again. */
    startAgain(without: (c: { kind: string; id: string }) => boolean = () => false): void {
        this.epoch++;
        for (const [key, c] of this.changes) if (without(c)) this.changes.delete(key);
    }

    addFile(bytes: Buffer | string): { sha256: string; size: number } {
        const b = Buffer.from(bytes as never);
        const sha = sha256(b);
        this.files.set(sha, b);
        return { sha256: sha, size: b.length };
    }

    /** Publishes a form and returns its item. */
    addForm(id: string, more: Json = {}, xform = '<h:html>made up</h:html>'): Json {
        const form = {
            project: 'project-1',
            xml_form_id: 'household',
            name: 'Household visit',
            titles: {},
            version_id: `${id}-v1`,
            version: '2026122601',
            state: 'open',
            xform: this.addFile(xform),
            attachments: [],
            encryption: { mode: 'sealed' },
            settings: { auto_send: true, keep_sent_days: 30, allow_edit_sent: true },
            ...more,
        };
        this.put('form', id, form);
        return form;
    }

    // ---- Requests ----

    /** Handles one request completely: what it changes is changed when this resolves. */
    async handle(method: string, url: string, headers: Headers, body: Buffer): Promise<Reply> {
        if (!url.startsWith(`${this.url}/`)) throw new TypeError('no such host');
        const path = url.slice(this.url.length);
        this.log.push(`${method} ${path.split('?')[0]}`);
        if (method === 'GET' && path === '/osp/v1/hello') return this.hello();
        if (method === 'GET' && path === '/osp/v1/site') return json({ site: this.descriptor() });
        const token = headers.get('Obhijatra-Request') ?? '';
        const enrolling = method === 'POST' && path === '/osp/v1/enrol';
        const request = enrolling ? await this.openEnrolment(body) : undefined;
        if (enrolling && !request) return this.refuse(400, 'cannot_open');
        const known = enrolling ? undefined : this.devices.get(claimedKid(token));
        if (!enrolling && !known) return this.refuse(401, 'unknown_device');
        const claims = check(token, 'request', (request?.request_jwk ?? known?.request) as Json);
        const hash = body.length > 0 ? sha256b64(body) : undefined;
        if (claims?.s !== this.id || claims.m !== method || claims.u !== path || claims.b !== hash)
            return this.refuse(401, 'bad_signature');
        const life = this.nonces.get(claims.n as string) ?? 0;
        if (life < this.now || this.used.has(claims.j as string)) return this.refuse(401, 'nonce_expired');
        if (!/^[A-Za-z0-9_-]{22,64}$/.test(claims.j as string)) return this.refuse(401, 'bad_signature');
        this.used.add(claims.j as string);
        if (known && known.status !== 'active' && !this.mayStill(known, path))
            return this.refuse(401, known.status);
        const reply = request
            ? this.enrol(request, claims)
            : await this.route(method, path, headers, body, claims, known as ServerDevice);
        const skew = (claims.t as number) - this.now;
        const more: Record<string, string> = { 'Obhijatra-Nonce': this.nonce(), ...reply.headers };
        if (Math.abs(skew) > 2 * 24 * 3_600_000) more['Obhijatra-Clock-Skew'] = String(skew);
        return { ...reply, headers: more };
    }

    /** What a device may still do after it was revoked, or after its person's account was disabled. */
    private mayStill(d: ServerDevice, path: string): boolean {
        const wiping = this.ordersFor(d).some(([, c]) => c.data.type === 'wipe');
        if (path.startsWith('/osp/v1/pull?')) return wiping;
        if (path === '/osp/v1/checkin') return wiping || this.wiped.has(d.id) || !d.refused;
        return path.startsWith('/osp/v1/packages') && !d.refused;
    }

    private ordersFor(d: ServerDevice) {
        return [...this.commands].filter(([, { device }]) => device === undefined || device === d.id);
    }

    /** Forgets all nonces, as a restart does. */
    forgetNonces(): void {
        this.nonces.clear();
    }

    /** Throws away the pieces of files that have not arrived in full, as after 30 days. */
    forgetPieces(): void {
        for (const p of this.packages.values()) {
            for (const b of p.blobs.values()) if (b.bytes.length < b.size) b.bytes = Buffer.alloc(0);
        }
    }

    private route(method: string, path: string, h: Headers, body: Buffer, claims: Json, d: ServerDevice) {
        const [, blob] = /^\/osp\/v1\/blobs\/([0-9a-f]{64})$/.exec(path) ?? [];
        const [, pkg, part] = /^\/osp\/v1\/packages\/([^/]+)\/blobs\/([0-9a-f]{64})$/.exec(path) ?? [];
        if (method === 'GET' && path.startsWith('/osp/v1/pull?')) return this.pull(path, claims, d);
        if (method === 'GET' && blob) return this.blob(blob, h.get('Range'));
        if (method === 'POST' && path === '/osp/v1/packages') return this.push(body, d);
        if (method === 'PATCH' && pkg && part) {
            return this.append(d, pkg, part, Number(h.get('Upload-Offset')), body);
        }
        if (path === '/osp/v1/checkin') return this.checkin(body, d);
        return this.refuse(404, 'not_found');
    }

    private nonce(): string {
        const n = randomBytes(12).toString('base64url');
        this.nonces.set(n, this.now + nonceLife);
        return n;
    }

    private refuse(status: number, code: string): Reply {
        const body = JSON.stringify({ status, code });
        return { status, body, headers: { 'Obhijatra-Nonce': this.nonce() } };
    }

    private hello(): Reply {
        return json({
            osp: [1],
            site: this.id,
            name: 'Test Organisation',
            fingerprints: [this.key, ...(this.nextKey ? [this.nextKey] : [])].map((k) => k.kid),
            time: this.now,
            nonce: this.nonce(),
        });
    }

    /** Opens the sealed body of an enrolment. */
    private async openEnrolment(body: Buffer): Promise<Json | undefined> {
        const age = new Decrypter();
        age.addIdentity(this.identity);
        try {
            const { sealed } = JSON.parse(body.toString()) as { sealed: string };
            const plain = await age.decrypt(new Uint8Array(Buffer.from(sealed, 'base64url')));
            return JSON.parse(Buffer.from(plain).toString()) as Json;
        } catch {
            return undefined;
        }
    }

    private enrol(b: Json, claims: Json): Reply {
        const code = this.codes.get(b.code as string);
        const [, payload = ''] = (b.enrolment as string).split('.');
        const claimed = JSON.parse(Buffer.from(payload, 'base64url').toString()) as Json;
        const enrolment = check(b.enrolment as string, 'enrol', claimed.record_jwk as Json);
        const kid = kidOf(b.request_jwk as Json);
        if (enrolment?.code !== b.code || enrolment?.request_kid !== kid || enrolment.site !== this.id)
            return this.refuse(401, 'bad_signature');
        // The same device may ask again when the answer was lost; nobody else can use the code.
        if (!code || (code.device && code.device !== kid)) return this.refuse(410, 'code_invalid');
        const known = this.devices.get(kid);
        if (known && !code.device) return this.refuse(409, 'key_in_use');
        code.device = kid;
        const device: ServerDevice = known ?? {
            id: randomUUID(),
            account: code.account,
            request: b.request_jwk as Json,
            record: enrolment.record_jwk as Json,
            status: 'active',
            refused: false,
            seqs: [],
            last: '',
            checkins: [],
        };
        this.devices.set(kid, device);
        return json({
            enrolled: this.key.sign('enrolled', {
                v: 1,
                site: this.id,
                j: claims.j,
                device: device.id,
                account: { id: code.account, name: code.name },
                request_kid: kid,
                record_kid: kidOf(device.record),
                iat: this.now,
            }),
        });
    }

    private pull(path: string, claims: Json, d: ServerDevice): Reply {
        const q = new URLSearchParams(path.split('?')[1]);
        const sent = q.get('cursor');
        const cursor = sent ? (JSON.parse(Buffer.from(sent, 'base64url').toString()) as Json) : null;
        const reset = cursor?.epoch !== this.epoch;
        const whole = reset || cursor?.whole === true;
        const after = reset ? 0 : (cursor?.seq as number);
        const waiting = [...this.changes.values()]
            .filter((c) => c.seq > after && !(whole && c.op === 'delete'))
            .filter((c) => c.account === undefined || c.account === d.account)
            .sort((a, b) => a.seq - b.seq);
        // A device that was cut off hears only the order to wipe.
        const cut = d.status !== 'active';
        const items = cut ? [] : waiting.slice(0, Math.min(Number(q.get('limit')), this.largestPage));
        const more = !cut && waiting.length > items.length;
        const orders = this.ordersFor(d)
            .filter(([, { data }]) => !cut || data.type === 'wipe')
            .map(([id, { data }]) => ({ kind: 'command', id, op: 'put', data }));
        const next = { epoch: this.epoch, seq: items.at(-1)?.seq ?? after, whole: whole && more };
        const body = JSON.stringify({
            v: 1,
            site: this.id,
            device: d.id,
            reset: reset && !cut,
            more,
            cursor: cut ? (sent ?? '') : b64(JSON.stringify(next)),
            time: this.now,
            items: [
                ...orders,
                ...items.map(({ kind, id, op, data }) => ({ kind, id, op, ...(data && { data }) })),
            ],
        });
        const page = { sha256: sha256(body), j: claims.j, device: d.id, iat: this.now };
        return json(body, { 'Obhijatra-Page': this.key.sign('page', page) });
    }

    private blob(sha: string, range: string | null): Reply {
        const file = this.files.get(sha);
        if (!file) return this.refuse(404, 'not_found');
        const [, from, to] = /^bytes=(\d+)-(\d+)$/.exec(range ?? '') ?? [];
        if (from === undefined) return { status: 200, body: file };
        return { status: 206, body: file.subarray(Number(from), Number(to) + 1) };
    }

    private async push(body: Buffer, d: ServerDevice): Promise<Reply> {
        const { packages } = JSON.parse(body.toString()) as {
            packages: { manifest: string; content?: string }[];
        };
        if (packages.length > 50 || body.length > 2 << 20) return this.refuse(413, 'too_large');
        const results = [];
        for (const p of packages) results.push(await this.take(p, d));
        return json({ results });
    }

    private async take({ manifest, content }: { manifest: string; content?: string }, d: ServerDevice) {
        const payload = check(manifest, 'package', d.record);
        if (!payload) throw new Error('the app sent a manifest with a bad signature');
        if (payload.device !== d.id || payload.account !== d.account || payload.site !== this.id)
            throw new Error('the app sent a manifest under a wrong name');
        const id = payload.package as string;
        const failed = this.fail(payload);
        if (failed) return { package: id, state: 'failed', code: failed };
        let p = this.packages.get(id);
        if (!p) {
            const parts = [payload.content, ...(payload.files as Json[])] as {
                sha256: string;
                size: number;
            }[];
            const blobs = new Map(parts.map((b) => [b.sha256, { size: b.size, bytes: Buffer.alloc(0) }]));
            p = { manifest, payload, device: d.id, blobs };
            this.packages.set(id, p);
            const next = payload.seq === (d.seqs.at(-1) ?? 0) + 1;
            if (next && payload.prev !== d.last) throw new Error('the chain of packages is broken');
            d.seqs.push(payload.seq as number);
            d.last = signedHash(manifest);
        }
        if (p.manifest !== manifest) throw new Error('two manifests for one package');
        const first = p.blobs.get((payload.content as Json).sha256 as string) as Blob;
        if (content !== undefined && first.bytes.length < first.size) {
            const bytes = Buffer.from(content, 'base64url');
            if (sha256(bytes) === (payload.content as Json).sha256) first.bytes = bytes;
        }
        return this.stateOf(id, p, d);
    }

    private async stateOf(id: string, p: ServerPackage, d: ServerDevice): Promise<Json> {
        const missing = [...p.blobs]
            .filter(([, b]) => b.bytes.length < b.size)
            .map(([sha, b]) => ({ sha256: sha, size: b.size, have: b.bytes.length }));
        if (missing.length > 0) return { package: id, state: 'incomplete', missing };
        p.receipt ??= await this.receive(p, d);
        // The very same receipt every time, unless the server signs with another key now.
        const [head = '', body = ''] = p.receipt.split('.');
        if (claimedKid(head) !== this.key.kid) {
            p.receipt = this.key.sign('receipt', Buffer.from(body, 'base64url').toString());
        }
        return { package: id, state: 'complete', receipt: p.receipt };
    }

    private async append(
        d: ServerDevice,
        id: string,
        sha: string,
        offset: number,
        body: Buffer,
    ): Promise<Reply> {
        const p = this.packages.get(id);
        const b = p?.blobs.get(sha);
        if (!p || !b || p.device !== d.id) return this.refuse(404, 'not_found');
        if (offset !== b.bytes.length) return json({ code: 'wrong_offset', have: b.bytes.length }, {}, 409);
        if (body.length > 4 << 20) return this.refuse(413, 'too_large');
        b.bytes = Buffer.concat([b.bytes, body]);
        if (b.bytes.length === b.size && sha256(b.bytes) !== sha) b.bytes = Buffer.alloc(0);
        const { state, receipt } = await this.stateOf(id, p, d);
        return json({ have: b.bytes.length, state, receipt });
    }

    /** What the holder of an identity reads in a package that has arrived. */
    openFor(id: string, identity: string): Promise<Received> {
        const p = this.packages.get(id) as ServerPackage;
        return openPackage(p.payload, identity, (sha) => (p.blobs.get(sha) as Blob).bytes);
    }

    /** Opens, checks and stores a complete package, and signs the receipt. */
    private async receive(p: ServerPackage, d: ServerDevice): Promise<string> {
        const m = p.payload;
        const receipt = (status: string, reason = '') =>
            this.key.sign('receipt', {
                v: 1,
                site: this.id,
                device: d.id,
                package: m.package,
                manifest: signedHash(p.manifest),
                status,
                reason,
                instance: m.instance,
                at: this.now,
            });
        const unknown = this.published.has(`${m.form}|${m.version}`) ? undefined : 'unknown_form';
        const refused = this.reject(m) ?? unknown;
        if (refused) return receipt('rejected', refused);
        let held = d.status === 'active' ? this.quarantine(m) : d.status;
        const record = m.mode === 'e2ee' ? unread(m) : await this.openFor(m.package as string, this.identity);
        if (isCalledOtherwise(record)) held ??= 'manifest_mismatch';
        const known = this.records.get(record.instance);
        if (known) {
            const same =
                known.xml === record.xml &&
                known.files.every((f, i) => record.files[i]?.bytes.equals(f.bytes));
            return same ? receipt('duplicate') : receipt('rejected', 'hash_conflict');
        }
        const earlier = new Map<string, Received['files']>();
        for (let x = this.records.get(record.replaces ?? ''); x; x = this.records.get(x.replaces ?? ''))
            earlier.set(x.instance, x.files);
        for (const file of record.files.filter((x) => x.from !== undefined)) {
            const kept = earlier.get(file.from as string);
            const same = kept?.find((x) => x.name === file.name && x.sha256 === file.sha256);
            if (same) file.bytes = same.bytes;
            else held = 'file_missing';
        }
        this.records.set(record.instance, record);
        this.stored.push(record.instance);
        this.tell(record, d.account, held !== undefined);
        return held ? receipt('quarantined', held) : receipt('accepted');
    }

    private checkin(body: Buffer, d: ServerDevice): Reply {
        const checkin = JSON.parse(body.toString()) as { commands: { id: string; result: string }[] };
        d.checkins.push(checkin);
        for (const { id } of checkin.commands) {
            if (this.commands.get(id)?.data.type === 'wipe') {
                d.status = 'device_revoked';
                this.wiped.add(d.id);
            }
            this.commands.delete(id);
        }
        return { status: 204 };
    }
}

/** Most records in these tests say nothing about themselves. One that does must say what its manifest says. */
function isCalledOtherwise({ xml, instance, replaces = '' }: Received): boolean {
    const said = (name: string) => new RegExp(`<(?:orx:)?${name}>([^<]*)<`).exec(xml)?.[1];
    const own = said('instanceID');
    return own !== undefined && (own !== instance || (said('deprecatedID') ?? '') !== replaces);
}

/** All that a server knows of a record that only the holders of the keys can open. */
const unread = (m: Json): Received => ({
    form: m.form as string,
    instance: m.instance as string,
    ...(typeof m.replaces === 'string' && { replaces: m.replaces }),
    xml: '',
    files: [],
    device: m.device as string,
    client: {},
});

/** Opens the sealed content with the site's key and checks it against crypto-v1.md, section 3. */
export async function openPackage(
    m: Json,
    identity: string,
    blob: (sha256: string) => Buffer,
): Promise<Received> {
    const read = async (sha: string) => {
        const sealed = blob(sha);
        if (sha256(sealed) !== sha) throw new Error('a sealed file has the wrong hash');
        const age = new Decrypter();
        age.addIdentity(identity);
        return Buffer.from(await age.decrypt(new Uint8Array(sealed)));
    };
    const content = JSON.parse((await read((m.content as Json).sha256 as string)).toString()) as {
        format: string;
        instance: string;
        files: { name: string; type: string; size: number; sha256: string; blob?: string; from?: string }[];
        client: Json;
    };
    if (content.format !== 'obhijatra-content/1') throw new Error('wrong format');
    const named = (m.files as Json[]).map((x) => x.sha256);
    const sent = content.files.filter((f) => f.blob !== undefined);
    if (new Set(sent.map((f) => f.blob)).size !== named.length) throw new Error('files are not those named');
    const files = [];
    for (const f of content.files) {
        const { name, type } = f;
        if (f.from !== undefined && f.blob === undefined) {
            files.push({ name, type, sha256: f.sha256, bytes: Buffer.alloc(0), from: f.from });
            continue;
        }
        if (!f.blob || !named.includes(f.blob)) throw new Error('a file is not in the manifest');
        const bytes = await read(f.blob);
        if (bytes.length !== f.size || sha256(bytes) !== f.sha256) throw new Error(`file ${f.name} is wrong`);
        files.push({ name, type, sha256: f.sha256, bytes });
    }
    return {
        form: m.form as string,
        instance: m.instance as string,
        ...(typeof m.replaces === 'string' && { replaces: m.replaces }),
        xml: content.instance,
        files,
        device: m.device as string,
        client: content.client,
    };
}

function json(value: unknown, headers: Record<string, string> = {}, status = 200): Reply {
    const body = typeof value === 'string' ? value : JSON.stringify(value);
    return { status, body, headers: { 'Content-Type': 'application/json', ...headers } };
}

/** Connects a server to the world without any faults. */
export function connect(world: World, server: FakeServer): void {
    world.network = async (_tab, url, init) => {
        const body = Buffer.from((init.body as Uint8Array | null) ?? []);
        return respond(await server.handle(init.method ?? 'GET', url, new Headers(init.headers), body));
    };
}

export function respond(r: Reply): Response {
    const body = r.body === undefined ? null : new Uint8Array(Buffer.from(r.body as never));
    return new Response(body, { status: r.status, headers: r.headers ?? {} });
}
