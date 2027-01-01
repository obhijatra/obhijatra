// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { MessageItem, SyncState } from '../../src/device';
import { readLink } from '../../src/device/sync/link';
import type { ListOut } from '../../src/lib/api/types.gen';
import { Field } from '../unit/device/field';
import { goodPin } from '../unit/device/shared/place';
import type { Someone } from './site';

// Collectors at work with a shared list of households. Their phones are real devices that run in Node:
// they join with a code, take the list along, and send sealed records, now or later.

export const HOUSEHOLDS = ['head', 'village', 'members', 'phone'] as const;
type Household = Partial<Record<(typeof HOUSEHOLDS)[number], string>>;

/** A form that adds a household to the list, or one that changes a household in it. */
const householdForm = (title: string, change: boolean) => `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
    xmlns:jr="http://openrosa.org/javarosa" xmlns:odk="http://www.opendatakit.org/xforms"
    xmlns:entities="http://www.opendatakit.org/xforms/entities">
  <h:head>
    <h:title>${title}</h:title>
    <model odk:xforms-version="1.0.0" entities:entities-version="2024.1.0">
      <instance>
        <data id="${change ? 'household-visit' : 'household-new'}" version="1">
          ${HOUSEHOLDS.map((name) => `<${name}/>`).join('')}
          <meta>
            <entity dataset="households" id="" ${change ? 'update="1" baseVersion="" trunkVersion="" branchId=""' : 'create="1"'}><label/></entity>
            <instanceID/>
          </meta>
        </data>
      </instance>
      ${change ? '<instance id="households" src="jr://file-csv/households.csv"/>' : ''}
      ${HOUSEHOLDS.map((name) => `<bind nodeset="/data/${name}" type="string" entities:saveto="${name}"/>`).join('')}
      <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
    </model>
  </h:head>
  <h:body>
    ${HOUSEHOLDS.map((name) => `<input ref="/data/${name}"><label>${name}</label></input>`).join('')}
  </h:body>
</h:html>`;

/** A project with a list of households, and the forms that work with it. */
export class Village {
    private constructor(
        readonly office: Someone,
        readonly project: string,
        readonly list: string,
        readonly forms: { register: string; visit: string },
    ) {}

    static async found(
        office: Someone,
        name: string,
        settings: Partial<ListOut['settings']> = {},
    ): Promise<Village> {
        const { id: project } = await office.project(name);
        const list = await office.call('POST /api/v1/projects/{project}/lists', {
            path: { project },
            body: {
                name: 'households',
                title: 'Households',
                properties: [...HOUSEHOLDS],
                settings: {
                    access: 'all',
                    property: '',
                    person_property: '',
                    approval: false,
                    conflicts: 'newest',
                    ...settings,
                },
            },
        });
        const publish = async (title: string, change: boolean) => {
            const xform = Buffer.from(householdForm(title, change));
            const sent = await office.http.post(`/api/v1/projects/${project}/uploads`, { data: xform });
            const { sha256 } = (await sent.json()) as { sha256: string };
            const files = change ? [{ name: 'households.csv', list: list.id }] : [];
            const converter = { name: 'by hand', version: '1', warnings: [] };
            const { id: form } = await office.call('POST /api/v1/projects/{project}/forms', {
                path: { project },
                body: { name: title, draft: { base: 0, xform: sha256, converter, files, notes: '' } },
            });
            const { draft } = await office.call('GET /api/v1/forms/{form}/draft', { path: { form } });
            const yes = { accept_warnings: true, accept_dangers: true };
            await office.call('POST /api/v1/forms/{form}/publish', {
                path: { form },
                body: { base: draft.version.saved_at, notes: '', ...yes },
            });
            return form;
        };
        const register = await publish('New household', false);
        const visit = await publish('Household visit', true);
        return new Village(office, project, list.id, { register, visit });
    }

    /** Adds a household at the office and gives its ID. */
    async household(label: string, data: Household): Promise<string> {
        const row = await this.office.call('POST /api/v1/lists/{list}/rows', {
            path: { list: this.list },
            body: { label, data },
        });
        return row.id;
    }

    /** Adds a collector to the team and gives them a phone, whose clock may be ahead. */
    async collector(name: string, model?: string, ahead?: number): Promise<Collector> {
        const roles = [{ role: 'collector', rows: { kind: 'all' as const } }];
        const { id } = await this.office.person({ name, roles }, this.project);
        return Collector.join(this, id, name, model, ahead);
    }
}

/** What a phone is, besides the app on it. */
interface Phone {
    browser: string;
    databases: IDBFactory;
    /** Bytes that are free. */
    free: number;
}

/** Lets Node be this phone while something is done on it: there is one of everything for all of them. */
async function on<T>({ browser, databases, free }: Phone, work: () => Promise<T>): Promise<T> {
    const estimate = () => Promise.resolve({ usage: 0, quota: free });
    const be = (userAgent: string, storage: object, indexedDB: IDBFactory) => {
        Object.defineProperty(navigator, 'userAgent', { configurable: true, value: userAgent });
        Object.defineProperty(navigator, 'storage', { configurable: true, value: storage });
        globalThis.indexedDB = indexedDB;
    };
    const before = [navigator.userAgent, {}, globalThis.indexedDB] as const;
    be(browser, { estimate }, databases);
    return work().finally(() => be(...before));
}

export class Collector {
    private ahead = 0;
    private offline = false;
    /** Whether something between the phone and the server stops its records. */
    private stuck = false;

    private constructor(
        private readonly at: Village,
        private readonly field: Field,
        readonly person: string,
        readonly name: string,
        /** The ID the server knows the phone by. */
        readonly phone: string,
        private readonly is: Phone,
    ) {}

    static async join(
        at: Village,
        person: string,
        name: string,
        model = 'Android 13; K',
        ahead = 0,
    ): Promise<Collector> {
        const { url } = await at.office.call('POST /api/v1/projects/{project}/team/{person}/enrolment', {
            path: { project: at.project, person },
            body: { hours: 24 },
        });
        const browser = `Mozilla/5.0 (Linux; ${model}) AppleWebKit/537.36 Chrome/143.0.0.0 Mobile Safari/537.36`;
        const field = await Field.empty();
        field.world.network = (_tab, url, init) => fetch(url, init);
        field.world.now = Date.now() + ahead;
        const phone: Phone = { browser, databases: globalThis.indexedDB, free: 8e9 };
        await on(phone, () =>
            field.do(async () => {
                const { id } = await field.device.enrol(readLink(url));
                field.engine = await field.device.createVault(id, goodPin);
            }),
        );
        const { devices } = await at.office.call('GET /api/v1/projects/{project}/devices', {
            path: { project: at.project },
        });
        const { id } = devices.find((x) => x.person === person)!; // the newest is first
        const her = new Collector(at, field, person, name, id, phone);
        her.ahead = ahead;
        her.connect();
        await her.sync();
        return her;
    }

    private work<T>(what: () => Promise<T>): Promise<T> {
        this.field.world.now = Math.max(this.field.world.now, Date.now() + this.ahead);
        return on(this.is, () => this.field.do(what));
    }

    /** Sets the clock of the phone ahead of the real time, or back. */
    clock(ahead: number): void {
        this.ahead = ahead;
        this.field.world.now = Date.now() + ahead;
    }

    /** Leaves this many bytes free on the phone. */
    fill(free: number): void {
        this.is.free = free;
    }

    private connect(): void {
        this.field.world.network = (_tab, url, init) =>
            this.offline
                ? Promise.reject(new TypeError('no network'))
                : this.stuck && url.includes('/osp/v1/packages')
                  ? Promise.resolve(new Response('', { status: 403 }))
                  : fetch(url, init);
    }

    /** "Send now", again and again while the server asks not to be so quick. */
    private async send(): Promise<SyncState> {
        for (let i = 0; i < 100; i++) {
            const state = await this.work(() => this.field.engine.sendNow({ overMobileData: true }));
            if (state.error !== 'busy') return state;
            await new Promise((r) => setTimeout(r, 500));
        }
        throw new Error(`The server was busy all the time for ${this.name}`);
    }

    /** Sends and fetches until there is nothing left to do. */
    async sync(): Promise<void> {
        for (let i = 0; i < 100; i++) {
            const { error, unsent, formFilesMissing } = await this.send();
            if (error) throw new Error(`${this.name}: ${error}`);
            if (!unsent && !formFilesMissing) return;
        }
        throw new Error(`${this.name} could not send everything`);
    }

    /** Learns that it was cut off, or has to forget everything, and then sends what it still may. */
    async leaves(): Promise<void> {
        await this.reports();
        for (let i = 0; i < 10 && (await this.send()).unsent; i++);
    }

    /** What the messages on the phone say, newest first. */
    async messages(): Promise<string[]> {
        const { library } = this.field.engine.vault;
        const all = await this.work(() => library.all<MessageItem>('message'));
        return all.sort((a, b) => b.at - a.at).map((x) => x.body);
    }

    /** The names of the households that are on the phone. */
    async households(): Promise<string[]> {
        const list = await this.work(() => this.field.engine.vault.rows.list(this.at.list));
        return list.find('').map((row) => row.label);
    }

    /** What the office asks this person to correct. */
    async corrections(): Promise<string[]> {
        const all = await this.work(() => this.field.engine.vault.records.list('sent'));
        return all.filter((r) => r.review === 'has_issues').map((r) => r.note);
    }

    get locked(): boolean {
        return this.field.engine.state.locked;
    }

    /** Says how the phone is doing, while something on the way stops its records. */
    async reports(): Promise<void> {
        this.stuck = true;
        await this.send();
        this.stuck = false;
    }

    /** Finishes a record about a household and keeps it on the phone until the next sync(). */
    private async finish(form: string, id: string, entity: string, label: string, answers: Household) {
        const { vault } = this.field.engine;
        const instance = `uuid:${crypto.randomUUID()}`;
        const values = HOUSEHOLDS.map((name) => `<${name}>${answers[name] ?? ''}</${name}>`).join('');
        const change = form === this.at.forms.visit;
        const xml =
            `<data id="${change ? 'household-visit' : 'household-new'}" version="1" xmlns:entities="http://www.opendatakit.org/xforms/entities">` +
            `${values}<meta><entity dataset="households" id="${id}" ${entity}><label>${label}</label></entity>` +
            `<instanceID>${instance}</instanceID></meta></data>`;
        this.offline = true;
        await this.work(async () => {
            const version = (await vault.library.form(form))?.ready;
            if (!version) throw new Error(`${this.name} has no form ${form}`);
            const made = await vault.records.create({ form, version, instance, xml, title: label });
            await this.field.engine.finalise(made);
        });
        this.offline = false;
    }

    /** Registers a new household and gives its ID. */
    async registers(label: string, answers: Household): Promise<string> {
        const id = crypto.randomUUID();
        await this.finish(this.at.forms.register, id, 'create="1"', label, answers);
        return id;
    }

    /**
     * Notes what is new about a household. Without `base` it is compared with the row on the phone; a
     * household the phone does not know gets the version that its ID would have there.
     */
    async visits(id: string, label: string, answers: Household, base?: number): Promise<void> {
        const row = await this.work(() => this.field.engine.vault.rows.row(this.at.list, id));
        const version = base ?? row?.version ?? 1;
        const known = { ...row?.data, ...answers } as Household;
        const entity = `update="1" baseVersion="${version}" trunkVersion="${version}" branchId=""`;
        await this.finish(this.at.forms.visit, id, entity, label, known);
    }
}
