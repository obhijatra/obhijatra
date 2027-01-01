// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { strToU8, zipSync } from 'fflate';
import type { FormOut, PublishIn } from '../../src/lib/api/types.gen';
import { readLink } from '../../src/device/sync/link';
import { Field } from '../unit/device/field';
import { goodPin } from '../unit/device/shared/place';
import type { Someone } from './site';

// Spreadsheets, forms and records for the tests of the Forms area. Everything in them is made up.

const escaped = (s: string) =>
    s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

type Rows = readonly (readonly string[])[];

/** An Excel workbook with these sheets, and a part for macros if it is to have any. */
export function excel(sheets: Record<string, Rows>, hasMacros = false): Buffer {
    const names = Object.keys(sheets);
    const main = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
    const office = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
    const links = 'http://schemas.openxmlformats.org/package/2006/relationships';
    const types = 'http://schemas.openxmlformats.org/package/2006/content-types';
    const kind = 'application/vnd.openxmlformats-officedocument.spreadsheetml';
    const book = hasMacros ? 'application/vnd.ms-excel.sheet.macroEnabled' : `${kind}.sheet`;
    const cell = (text: string) => `<c t="inlineStr"><is><t>${escaped(text)}</t></is></c>`;
    const files: Record<string, string> = {
        '[Content_Types].xml':
            `<Types xmlns="${types}"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
            `<Override PartName="/xl/workbook.xml" ContentType="${book}.main+xml"/>` +
            names
                .map((_, i) => `<Override PartName="/xl/s${i}.xml" ContentType="${kind}.worksheet+xml"/>`)
                .join('') +
            '</Types>',
        '_rels/.rels': `<Relationships xmlns="${links}"><Relationship Id="a" Type="${office}/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
        'xl/workbook.xml':
            `<workbook xmlns="${main}" xmlns:r="${office}"><sheets>` +
            names.map((n, i) => `<sheet name="${n}" sheetId="${i + 1}" r:id="s${i}"/>`).join('') +
            '</sheets></workbook>',
        'xl/_rels/workbook.xml.rels':
            `<Relationships xmlns="${links}">` +
            names
                .map((_, i) => `<Relationship Id="s${i}" Type="${office}/worksheet" Target="s${i}.xml"/>`)
                .join('') +
            '</Relationships>',
    };
    if (hasMacros) files['xl/vbaProject.bin'] = 'made up';
    names.forEach((n, i) => {
        const rows = sheets[n]!.map((row) => `<row>${row.map(cell).join('')}</row>`).join('');
        files[`xl/s${i}.xml`] = `<worksheet xmlns="${main}"><sheetData>${rows}</sheetData></worksheet>`;
    });
    return Buffer.from(
        zipSync(Object.fromEntries(Object.entries(files).map(([name, text]) => [name, strToU8(text)]))),
    );
}

const EXCEL = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

/** The sheets of a small form about tube wells, in English and Bangla. */
export const wells = (): Record<'survey' | 'choices' | 'settings', string[][]> => ({
    survey: [
        ['type', 'name', 'label::English (en)', 'label::Bangla (bn)', 'required'],
        ['text', 'owner', 'Who owns the tube well?', 'নলকূপটি কার?', 'yes'],
        ['integer', 'depth', 'How deep is it, in feet?', 'কত ফুট গভীর?', ''],
        ['select_one state', 'state', 'Does it give water?', 'পানি ওঠে?', ''],
    ],
    choices: [
        ['list_name', 'name', 'label::English (en)', 'label::Bangla (bn)'],
        ['state', 'good', 'Yes, all year', 'হ্যাঁ, সারা বছর'],
        ['state', 'dry', 'Dry in spring', 'চৈত্রে শুকিয়ে যায়'],
        ['state', 'broken', 'It is broken', 'নষ্ট'],
    ],
    settings: [
        ['form_title', 'form_id', 'version', 'default_language'],
        ['Tube wells', 'tube-wells', '', 'English (en)'],
    ],
});

/** A file as Playwright gives it to an input. */
export const file = (name: string, content: Buffer | string, mimeType = 'application/octet-stream') => ({
    name,
    mimeType,
    buffer: Buffer.from(content),
});
export const workbook = (sheets: Record<string, Rows>, name = 'tube-wells.xlsx') =>
    file(name, excel(sheets, name.endsWith('.xlsm')), EXCEL);
export const csv = (name: string, rows: Rows) =>
    file(
        name,
        rows.map((r) => r.map((c) => `"${c.replace(/"/g, '""')}"`).join(',')).join('\r\n'),
        'text/csv',
    );

/** A picture that every browser can show: one blue dot. */
export const picture = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mMQS23+DwADkQH+hVcF3QAAAABJRU5ErkJggg==',
    'base64',
);

export interface Ask {
    name: string;
    /** The type as an XForm names it. With choices it is a choice of one. */
    type?: string;
    label: string;
    bangla?: string;
    choices?: readonly (readonly [name: string, label: string, bangla?: string])[];
    /** Takes the choices from this file instead. */
    from?: string;
    /** A picture beside the question. */
    image?: string;
    /** Rules, as the bind has them: `relevant="…"`. */
    rules?: string;
    /** Asks for a file of this kind, such as `application/*`. */
    media?: string;
}

/** An XForm with these questions, as the converter would write it. `own` is how a record gets its ID. */
export function xform(
    id: string,
    version: string,
    title: string,
    asks: readonly Ask[],
    own = 'jr:preload="uid"',
): string {
    const texts: [id: string, en: string, bn: string, image?: string][] = [];
    const say = (at: string, en: string, bn = en, image?: string) => {
        texts.push(image ? [at, en, bn, image] : [at, en, bn]);
        return `<label ref="jr:itext('${at}')"/>`;
    };
    const lists: string[] = [];
    const body = asks.map(({ name, label, bangla, choices, from, image, media }) => {
        const at = `ref="/data/${name}"`;
        const l = say(name, label, bangla, image);
        if (from) {
            lists.push(`<instance id="${name}" src="jr://file-csv/${from}"/>`);
            return `<select1 ${at}>${l}<itemset nodeset="instance('${name}')/root/item"><value ref="name"/><label ref="label"/></itemset></select1>`;
        }
        if (media) return `<upload ${at} mediatype="${media}">${l}</upload>`;
        if (!choices) return `<input ${at}>${l}</input>`;
        const items = choices.map(
            ([value, en, bn]) =>
                `<item>${say(`${name}-${value}`, en, bn)}<value>${escaped(value)}</value></item>`,
        );
        return `<select1 ${at}>${l}${items.join('')}</select1>`;
    });
    const language = (tag: string, i: 1 | 2) =>
        `<translation lang="${tag}">${texts
            .map(
                ([at, en, bn, image]) =>
                    `<text id="${at}"><value>${escaped(i === 1 ? en : bn)}</value>${
                        image ? `<value form="image">jr://images/${image}</value>` : ''
                    }</text>`,
            )
            .join('')}</translation>`;
    return `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
<h:head><h:title>${escaped(title)}</h:title><model>
<itext>${language('English (en)', 1)}${language('Bangla (bn)', 2)}</itext>
<instance><data id="${id}" version="${version}">${asks.map((a) => `<${a.name}/>`).join('')}<meta><instanceID/></meta></data></instance>
${lists.join('')}
${asks.map((a) => `<bind nodeset="/data/${a.name}" type="${a.type ?? 'string'}" ${a.rules ?? ''}/>`).join('')}
<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" ${own}/>
</model></h:head><h:body>${body.join('')}</h:body></h:html>`;
}

/** The questions of the form about tube wells, as wells() has them. */
export const WELLS: readonly Ask[] = [
    { name: 'owner', label: 'Who owns the tube well?', bangla: 'নলকূপটি কার?' },
    { name: 'depth', type: 'int', label: 'How deep is it, in feet?', bangla: 'কত ফুট গভীর?' },
    {
        name: 'state',
        label: 'Does it give water?',
        bangla: 'পানি ওঠে?',
        choices: [
            ['good', 'Yes, all year', 'হ্যাঁ, সারা বছর'],
            ['dry', 'Dry in spring', 'চৈত্রে শুকিয়ে যায়'],
            ['broken', 'It is broken', 'নষ্ট'],
        ],
    },
];

interface Version {
    name?: string;
    version?: string;
    asks?: readonly Ask[];
    /** How a record gets its ID, if not by chance: `calculate="…"`. */
    own?: string | undefined;
    /** Attached files. A text names the shared list that gives the file. */
    files?: Record<string, Buffer | { list: string }>;
    source?: Buffer;
    warnings?: string[];
    notes?: string;
}

/** Puts forms onto the server without the website, to begin a test with. */
export class Desk {
    constructor(
        readonly who: Someone,
        readonly project: string,
    ) {}

    static async open(who: Someone, project: string): Promise<Desk> {
        return new Desk(who, (await who.project(project)).id);
    }

    async upload(data: Buffer | string): Promise<string> {
        const to = `/api/v1/projects/${this.project}/uploads`;
        const res = await this.who.http.post(to, { data: Buffer.from(data) });
        return ((await res.json()) as { sha256: string }).sha256;
    }

    private async version(id: string, base: number, v: Version) {
        const { name = 'Tube wells', version = '1', asks = WELLS, files = {}, source, warnings = [] } = v;
        return {
            base,
            xform: await this.upload(xform(id, version, name, asks, v.own)),
            ...(source && { source: await this.upload(source), source_name: `${id}.xlsx` }),
            converter: { name: 'pyxform', version: '4.0.0', warnings },
            files: await Promise.all(
                Object.entries(files).map(async ([as, f]) =>
                    'list' in f
                        ? { name: as, list: f.list }
                        : { name: as, sha256: await this.upload(f as Buffer) },
                ),
            ),
            notes: v.notes ?? '',
        };
    }

    /** Adds a form as a draft. */
    async draft(id: string, v: Version = {}): Promise<FormOut> {
        return this.who.call('POST /api/v1/projects/{project}/forms', {
            path: { project: this.project },
            body: { name: v.name ?? 'Tube wells', draft: await this.version(id, 0, v) },
        });
    }

    /** Saves the next draft of a form. */
    async next(form: string, id: string, v: Version): Promise<void> {
        await this.who.call('PUT /api/v1/forms/{form}/draft', {
            path: { form },
            body: await this.version(id, 0, v),
        });
    }

    async publish(form: string, more: Partial<PublishIn> = {}): Promise<FormOut> {
        const path = { form };
        const { draft } = await this.who.call('GET /api/v1/forms/{form}/draft', { path });
        const { saved_at: base, notes } = draft.version;
        return this.who.call('POST /api/v1/forms/{form}/publish', {
            path,
            body: { base, notes, accept_warnings: true, accept_dangers: true, ...more },
        });
    }

    /** Adds a form and publishes it. */
    async form(id = 'tube-wells', v: Version = {}): Promise<FormOut> {
        return this.publish((await this.draft(id, v)).id);
    }
}

/** The device of a collector, who sends records of the form about tube wells. */
export async function collect(
    desk: Desk,
    form: FormOut,
    n: number,
    who = 'Rina Das',
    state = 'good',
): Promise<void> {
    const { who: office, project } = desk;
    const { id } = await office.person(
        { name: who, roles: [{ role: 'collector', rows: { kind: 'all' } }] },
        project,
    );
    const code = await office.call('POST /api/v1/projects/{project}/team/{person}/enrolment', {
        path: { project, person: id },
        body: { hours: 24 },
    });
    const field = await Field.empty();
    field.world.now = Date.now();
    field.world.network = (_tab, url, init) => fetch(url, init);
    await field.do(async () => {
        const { link } = await field.device.findSite(readLink(code.url));
        const device = await field.device.enrol(link);
        field.engine = await field.device.createVault(device.id, goodPin);
    });
    const send = async () => {
        for (let i = 0; i < 100; i++) {
            field.world.now = Math.max(field.world.now, Date.now());
            const s = await field.do(() => field.engine.sendNow({ overMobileData: true }));
            if (!s.error && !s.unsent && !s.formFilesMissing) return;
            if (s.error && s.error !== 'busy') throw new Error(s.error);
            await new Promise((r) => setTimeout(r, 200));
        }
        throw new Error('The device could not send everything');
    };
    await send();
    const { vault } = field.engine;
    for (let i = 0; i < n; i++)
        await field.do(async () => {
            const version = (await vault.library.form(form.id))?.ready;
            if (!version) throw new Error(`The device has no form ${form.name}`);
            const instance = `uuid:${crypto.randomUUID()}`;
            const record = await vault.records.create({
                form: form.id,
                version,
                instance,
                title: `Well ${i + 1}`,
                xml: `<data id="${form.xml_form_id}" version="${form.version}"><owner>Karim ${i + 1}</owner><depth>${120 + i}</depth><state>${state}</state><meta><instanceID>${instance}</instanceID></meta></data>`,
            });
            await field.engine.finalise(record, { files: [] });
        });
    await send();
}
