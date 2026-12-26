// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { deflateSync } from 'node:zlib';
import { readLink } from '../../src/device/sync/link';
import { Field } from '../unit/device/field';
import { goodPin } from '../unit/device/shared/place';
import type { Someone } from './site';

// Records as they come in from the field: a real device, running in Node, sends them to the server.

/** A form about a visit to a household, with one question of nearly every kind. */
export const visitForm = readFileSync(new URL('./forms/visit.xml', import.meta.url), 'utf8');

export interface Sent {
    xml: string;
    instance: string;
    title: string;
    files?: { name: string; type: string; blob: Blob }[];
}

/** Publishes a form and gives its ID. */
export async function publish(
    who: Someone,
    project: string,
    name: string,
    xform: string,
    recipients: string[] = [],
): Promise<string> {
    const res = await who.http.post(`/api/v1/projects/${project}/uploads`, { data: Buffer.from(xform) });
    const { sha256 } = (await res.json()) as { sha256: string };
    const converter = { name: 'by hand', version: '1', warnings: [] };
    const draft = { base: 0, xform: sha256, converter, files: [], notes: '' };
    const form = await who.call('POST /api/v1/projects/{project}/forms', {
        path: { project },
        body: { name, draft },
    });
    const path = { form: form.id };
    if (recipients.length)
        await who.call('PUT /api/v1/forms/{form}/encryption', { path, body: { mode: 'e2ee', recipients } });
    const saved = await who.call('GET /api/v1/forms/{form}/draft', { path });
    await who.call('POST /api/v1/forms/{form}/publish', {
        path,
        body: {
            base: saved.draft.version.saved_at,
            notes: '',
            accept_warnings: true,
            accept_dangers: true,
        },
    });
    return form.id;
}

/** What the browser of the made-up phone calls itself. */
const PHONE = 'Mozilla/5.0 (Linux; Android 13; K) AppleWebKit/537.36 Chrome/143.0.0.0 Mobile Safari/537.36';

/** Does something as that browser and not as Node. */
async function onPhone<T>(work: () => Promise<T>): Promise<T> {
    const { userAgent } = navigator;
    const be = (value: string) =>
        Object.defineProperty(navigator, 'userAgent', { configurable: true, value });
    be(PHONE);
    try {
        return await work();
    } finally {
        be(userAgent);
    }
}

/** The device of a collector. */
export class Phone {
    private constructor(
        private readonly field: Field,
        readonly person: string,
        readonly name: string,
    ) {}

    /** Adds a collector to a project and connects a device for them. */
    static async connect(office: Someone, project: string, name: string): Promise<Phone> {
        const { id } = await office.person(
            { name, roles: [{ role: 'collector', rows: { kind: 'all' } }] },
            project,
        );
        const code = await office.call('POST /api/v1/projects/{project}/team/{person}/enrolment', {
            path: { project, person: id },
            body: { hours: 24 },
        });
        const field = await Field.empty();
        field.world.now = Date.now();
        field.world.network = (_tab, url, init) => fetch(url, init);
        const phone = new Phone(field, id, name);
        await field.do(async () => {
            const found = await field.device.findSite(readLink(code.url));
            const device = await onPhone(() => field.device.enrol(found.link));
            field.engine = await field.device.createVault(device.id, goodPin);
        });
        await phone.sync();
        return phone;
    }

    /** "Send now", until there is nothing left to do. */
    async sync(): Promise<void> {
        for (let i = 0; i < 100; i++) {
            this.field.world.now = Math.max(this.field.world.now, Date.now());
            const s = await this.field.do(() =>
                onPhone(() => this.field.engine.sendNow({ overMobileData: true })),
            );
            if (!s.error && !s.unsent && !s.formFilesMissing) return;
            // The server asks for patience, and the clock of the made-up device does not run by itself.
            if (s.error === 'busy') await new Promise((r) => setTimeout(r, 500));
            else if (s.error) throw new Error(`${this.name}: ${s.error}`);
        }
        throw new Error(`${this.name} could not send everything`);
    }

    /**
     * Finishes records, which then wait on the device until sync(). `corrects` is the device's own ID
     * of the record that they replace; such IDs are what it gives.
     */
    async finish(form: string, records: Sent[], corrects?: string): Promise<string[]> {
        const { vault } = this.field.engine;
        const ids: string[] = [];
        for (const { files = [], ...record } of records) {
            const id = await this.field.do(async () => {
                const summary = await vault.library.form(form);
                if (!summary?.ready) throw new Error(`the phone has no form ${form}`);
                // The collector has compared the keys of an end-to-end encrypted form with their holder.
                if (summary.sealingChange) await vault.library.acceptSealing(form, summary.sealingChange);
                const made = await vault.records.create({
                    ...record,
                    form,
                    version: summary.ready,
                    ...(corrects && { corrects }),
                });
                const have = await vault.files.list(made);
                for (const f of files)
                    if (!have.some((h) => h.name === f.name))
                        await vault.files.add(made, f.name, f.type, f.blob);
                await this.field.engine.finalise(made, { files: files.map((f) => f.name) });
                return made;
            });
            ids.push(id);
        }
        return ids;
    }

    /** Finishes records and sends them. */
    async send(form: string, records: Sent[], corrects?: string): Promise<string[]> {
        const ids = await this.finish(form, records, corrects);
        await this.sync();
        return ids;
    }
}

// ---- Made-up households ----

const HEADS = [
    'Rahima Khatun',
    'Jahid Hasan',
    'Shahnaz Begum',
    'Abdul Karim',
    'Momena Bewa',
    'Nurul Islam',
    'Farida Yasmin',
    'Ruma Akter',
    'Sohrab Ali',
    'Hasina Begum',
    'Kamal Uddin',
    'Anowara Khatun',
];
const UNIONS = {
    kanchipara: [25.244, 89.632],
    fazlupur: [25.186, 89.688],
    gazaria: [25.213, 89.601],
    haldia: [25.152, 89.572],
    raomari: [25.563, 89.848],
    jatrapur: [25.791, 89.71],
} as const;
const VILLAGES = ['Uttar Char', 'Purba Para', 'Kaluar Char', 'Dakshin Para', 'Notun Bazar'];
const CROPS = ['rice', 'jute', 'maize', 'vegetables'];

/** A number from 0 to 1 that is always the same for the same place in the row. */
const dice = (n: number, k: number) => {
    const x = Math.sin(n * 127.1 + k * 311.7) * 43758.5453;
    return x - Math.floor(x);
};
const of = <T>(all: readonly T[], x: number): T => all[Math.floor(x * all.length)]!;

export interface VisitMore {
    /** Leaves answers out or gives others, by the name of the element. */
    answers?: Record<string, string>;
    files?: boolean;
    /** The instance that this one corrects. */
    corrects?: string;
    minutes?: number;
}

/** The household with this number. The same number always gives the same answers. */
export function visit(n: number, { answers = {}, files = false, corrects, minutes }: VisitMore = {}): Sent {
    const instance = `uuid:${crypto.randomUUID()}`;
    const union = of(Object.keys(UNIONS) as (keyof typeof UNIONS)[], dice(n, 1));
    const [lat, lon] = UNIONS[union];
    const size = 2 + Math.floor(dice(n, 2) * 6);
    const crops = CROPS.filter((_, i) => dice(n, 10 + i) > 0.55);
    const begun = Date.now() - (n % 30) * 86_400_000 - Math.floor(dice(n, 3) * 6 * 3_600_000);
    const took = (minutes ?? 9 + dice(n, 4) * 25) * 60_000;
    const iso = (ms: number) => new Date(ms).toISOString().replace('Z', '+00:00');
    const spot = [lat + (dice(n, 5) - 0.5) / 25, lon + (dice(n, 6) - 0.5) / 25];
    const a: Record<string, string> = {
        start: iso(begun),
        end: iso(begun + took),
        district: lat > 25.4 ? 'kurigram' : 'gaibandha',
        union,
        village: of(VILLAGES, dice(n, 7)),
        spot: `${spot[0]!.toFixed(6)} ${spot[1]!.toFixed(6)} 21.0 6.5`,
        head: `${HEADS[n % HEADS.length]}`,
        phone: `01700${String(100000 + n * 37).slice(-6)}`,
        size: String(size),
        income: String(Math.round((4000 + dice(n, 8) * 14000) / 50) * 50),
        crops: crops.join(' ') || 'none',
        water: dice(n, 9) > 0.3 ? 'yes' : 'no',
        planted: new Date(begun - 40 * 86_400_000).toISOString().slice(0, 10),
        plot: [
            [0, 0],
            [0, 0.0006],
            [0.0004, 0.0006],
            [0.0004, 0],
            [0, 0],
        ]
            .map(([y, x]) => `${(spot[0]! + y!).toFixed(6)} ${(spot[1]! + x!).toFixed(6)} 0 0`)
            .join(';'),
        house: '',
        voice: '',
        signature: '',
        remark:
            n % 7 === 3 ? 'The house stands on a new char. The family moved here after the last flood.' : '',
        ...answers,
    };
    const has = files
        ? [
              { name: `house-${n}.png`, type: 'image/png', blob: drawing(320, 200, n) },
              { name: `voice-${n}.wav`, type: 'audio/wav', blob: tone(1) },
              { name: `signature-${n}.png`, type: 'image/png', blob: drawing(240, 80, -1) },
          ]
        : [];
    if (files) [a.house, a.voice, a.signature] = has.map((f) => f.name) as [string, string, string];
    const members = Array.from({ length: Number(a.size) || 0 }, (_, i) => {
        const name = i === 0 ? a.head : of(HEADS, dice(n, 20 + i));
        const age = i === 0 ? 30 + Math.floor(dice(n, 40) * 40) : Math.floor(dice(n, 30 + i) * 60);
        return `<member><name>${name}</name><age>${age}</age><sex>${dice(n, 50 + i) > 0.5 ? 'female' : 'male'}</sex></member>`;
    }).join('');
    const tags = (...names: string[]) => names.map((t) => `<${t}>${a[t]}</${t}>`).join('');
    const title = `${a.head}, ${a.village}`;
    const xml =
        `<data id="household-visit" version="1">${tags('start', 'end')}` +
        `<place>${tags('district', 'union', 'village', 'spot')}</place>` +
        `<family>${tags('head', 'phone', 'size')}</family>${members}` +
        `<living>${tags('income', 'crops', 'water', 'plot', 'planted')}</living>` +
        `<proof>${tags('house', 'voice', 'signature')}</proof>${tags('remark')}` +
        `<meta><instanceID>${instance}</instanceID>` +
        (corrects ? `<deprecatedID>${corrects}</deprecatedID>` : '') +
        `<instanceName>${title}</instanceName></meta></data>`;
    return { xml, instance, title, files: has };
}

export const visits = (from: number, to: number, more?: VisitMore) =>
    Array.from({ length: to - from }, (_, i) => visit(from + i, more));

// ---- Made-up pictures and sounds ----

/** A small picture: a house on a field, or a line like a signature. */
function drawing(w: number, h: number, seed: number): Blob {
    const px = Buffer.alloc(h * (1 + w * 3), 255);
    const put = (x: number, y: number, [r, g, b]: readonly [number, number, number]) => {
        if (x < 0 || y < 0 || x >= w || y >= h) return;
        px.set([r, g, b], y * (1 + w * 3) + 1 + x * 3);
    };
    for (let y = 0; y < h; y++) {
        px[y * (1 + w * 3)] = 0;
        for (let x = 0; x < w && seed >= 0; x++) {
            const sky = y < h * 0.55;
            put(x, y, sky ? [196, 221, 236] : [142 - (seed % 5) * 8, 176, 104]);
            const [cx, top] = [w * (0.35 + (seed % 4) * 0.1), h * 0.3];
            const roof = y >= top && y < h * 0.48 && Math.abs(x - cx) < (y - top) * 1.6 + 6;
            const wall = y >= h * 0.48 && y < h * 0.76 && Math.abs(x - cx) < w * 0.15;
            if (roof) put(x, y, [138, 92, 62]);
            if (wall) put(x, y, Math.abs(x - cx) < 9 ? [96, 66, 48] : [222, 203, 168]);
        }
    }
    if (seed < 0)
        for (let i = 0; i < 4000; i++) {
            const s = i / 4000;
            const x = Math.round(w * (0.1 + s * 0.8));
            const y = Math.round(h / 2 + Math.sin(s * 26) * h * 0.28 * (1 - s) + Math.cos(s * 9) * 6);
            for (const d of [0, 1]) put(x, y + d, [28, 38, 70]);
        }
    const crc = (b: Buffer) => {
        let c = ~0;
        for (const byte of b) {
            c ^= byte;
            for (let k = 0; k < 8; k++) c = c & 1 ? (c >>> 1) ^ 0xedb88320 : c >>> 1;
        }
        return ~c >>> 0;
    };
    const chunk = (type: string, data: Buffer) => {
        const body = Buffer.concat([Buffer.from(type), data]);
        const out = Buffer.alloc(body.length + 8);
        out.writeUInt32BE(data.length, 0);
        body.copy(out, 4);
        out.writeUInt32BE(crc(body), body.length + 4);
        return out;
    };
    const head = Buffer.alloc(13);
    head.writeUInt32BE(w, 0);
    head.writeUInt32BE(h, 4);
    head.set([8, 2, 0, 0, 0], 8);
    const png = Buffer.concat([
        Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
        chunk('IHDR', head),
        chunk('IDAT', deflateSync(px)),
        chunk('IEND', Buffer.alloc(0)),
    ]);
    return new Blob([new Uint8Array(png)], { type: 'image/png' });
}

/** A quiet tone of so many seconds, as a WAV file. */
function tone(seconds: number): Blob {
    const rate = 8000;
    const data = Buffer.alloc(rate * seconds);
    for (let i = 0; i < data.length; i++)
        data[i] = 128 + Math.round(Math.sin((i / rate) * 440 * 2 * Math.PI) * 30);
    const head = Buffer.alloc(44);
    head.write('RIFF', 0);
    head.writeUInt32LE(36 + data.length, 4);
    head.write('WAVEfmt ', 8);
    head.writeUInt32LE(16, 16);
    head.writeUInt16LE(1, 20);
    head.writeUInt16LE(1, 22);
    head.writeUInt32LE(rate, 24);
    head.writeUInt32LE(rate, 28);
    head.writeUInt16LE(1, 32);
    head.writeUInt16LE(8, 34);
    head.write('data', 36);
    head.writeUInt32LE(data.length, 40);
    return new Blob([new Uint8Array(Buffer.concat([head, data]))], { type: 'audio/wav' });
}
