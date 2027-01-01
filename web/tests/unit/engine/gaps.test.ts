// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * What forms can ask for and the browser does not do, one test for each entry in conformance/web-gaps.md. A test
 * here that fails may be good news: the engine has learnt something, and the entry can go.
 */

import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import type { SessionOptions } from '@/engine/types';
import { openBrowser, type EngineBrowser } from './browser';
import { form, input, META } from './form';

let browser: EngineBrowser;
beforeAll(async () => {
    browser = await openBrowser();
}, 120_000);
afterAll(() => browser?.close());

/** The code of the refusal, or null when the form opens. */
function refusal(xform: string, files: Record<string, string> = {}): Promise<string | null> {
    const test = { name: '', steps: [] };
    return browser.page.evaluate(async (given) => (await globalThis.tools.refusal(given))?.code ?? null, {
        xform,
        files,
        test,
    });
}

interface Opened {
    readonly xform: string;
    readonly files?: Record<string, string>;
    readonly options?: Pick<SessionOptions, 'record' | 'device' | 'user' | 'language'>;
}

/** The finished record of a form nobody has answered anything in. */
function finished({ xform, files = {}, options = {} }: Opened): Promise<string> {
    return browser.page.evaluate(
        async ({ xform, files, options }) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform, attachments: async (n) => files[n] ?? null });
            const mode = options.record ? 'edit' : 'new';
            const session = await engine.createSession(definition, { mode, ...options });
            const result = await session.finalise();
            if (!result.ok) throw new Error('not finalised');
            return result.record.xml;
        },
        { xform, files, options },
    );
}

/** The labels of the choices of `/data/pick`. */
function choices({ xform, files = {}, options = {} }: Opened): Promise<string[]> {
    return browser.page.evaluate(
        async ({ xform, files, options }) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform, attachments: async (n) => files[n] ?? null });
            const session = await engine.createSession(definition, { mode: 'new', ...options });
            const pick = session.find('pick');
            return pick?.kind === 'question' ? pick.choices.map((c) => c.label.plain) : [];
        },
        { xform, files, options },
    );
}

function calculation(expression: string): string {
    return form({
        data: `<name/><c/>${META}`,
        binds: `<bind nodeset="/data/c" type="string" calculate="${expression}"/>`,
        body: input('name'),
    });
}

describe('forms that are refused', () => {
    it.each([
        'intersects(/data/name)',
        "extract-signed(/data/name, 'key')",
        "property('deviceid')",
        'depend(/data/name)',
        // Functions of other tools, seen in forms that were written for them.
        'duration()',
        'username()',
        "device-info('model')",
        "hash('a', 'b')",
        "item-at(' ', /data/name, 1)",
        "de-duplicate(' ', /data/name)",
        'geo-scatter(/data/name, 5)',
        'format-number(/data/name)',
        'rank-value(/data/name, 1)',
        'collect-is-phone-app()',
        'phone-call-duration()',
        'upper(/data/name)',
    ])('the function %s', async (expression) => {
        expect(await refusal(calculation(expression))).toBe('form_function_missing');
    });

    it.each(['%A', '%B', '%Z', '%W', '%%'])('the date code %s', async (code) => {
        expect(await refusal(calculation(`format-date(today(), '%Y ${code}')`))).toBe(
            'form_function_missing',
        );
        expect(await refusal(calculation("format-date(today(), '%Y %b')"))).toBeNull();
    });

    it.each([
        'count(//name)',
        '/data/descendant::name',
        'ancestor::data/name',
        'parent::data/name',
        "concat(/data/name/text(), '')",
        'count(/data/@*)',
        "count(/data[.//name = 'x'])",
        'count(/data/*)',
        "count(current()/../*[. != ''])",
    ])('the way through the form in %s', async (expression) => {
        expect(await refusal(calculation(expression))).toBe('form_expression');
    });

    it('but not the ways that JavaRosa knows', async () => {
        const ways = ['/child::data/child::name', 'parent::node()/name', '/data/attribute::id'];
        for (const way of ways) expect(await refusal(calculation(way))).toBeNull();
    });

    it('several sets of columns in one search()', async () => {
        const item = (v: string) => `<item><label>${v}</label><value>${v}</value></item>`;
        const xform = (items: string) =>
            form({
                data: `<pick/>${META}`,
                body: `<select1 ref="/data/pick" appearance="search('a')"><label>x</label>${items}</select1>`,
            });
        const files = { 'a.csv': 'code,title\n1,One\n' };
        expect(await refusal(xform(item('code') + item('title')), files)).toBe('form_unusable');
        expect(await refusal(xform(item('code')), files)).toBeNull();
    });
});

it('refuses an external list asked for in a way pyxform does not write', async () => {
    const xform = (query: string) =>
        form({
            data: `<pick/>${META}`,
            body: `<input ref="/data/pick" query="${query}"><label>x</label></input>`,
        });
    const files = { 'itemsets.csv': 'list_name,name,label\nv,a,A\n' };
    expect(await refusal(xform("instance('v')/other"), files)).toBe('form_unusable');
    expect(await refusal(xform("instance('v')/root/item"), files)).toBeNull();
});

describe('what is left empty', () => {
    it('the SIM card and the like, which a browser does not tell', async () => {
        const names = ['deviceid', 'simserial', 'subscriberid', 'phonenumber', 'email'];
        const xform = form({
            data: names.map((n) => `<${n}/>`).join('') + META,
            binds: names
                .map(
                    (n) =>
                        `<bind nodeset="/data/${n}" type="string" jr:preload="property" jr:preloadParams="${n}"/>`,
                )
                .join(''),
            body: '',
        });
        const options = { device: 'web:1', user: { email: 'a@example.org', phone: '01700000000' } };
        const xml = await finished({ xform, options });
        for (const name of ['simserial', 'subscriberid']) expect(xml).toContain(`<${name}/>`);
        expect(xml).toContain('<deviceid>web:1</deviceid>');
        expect(xml).toContain('<phonenumber>01700000000</phonenumber>');
    });

    it('a place at exactly 0, 0', async () => {
        const xform = form({
            data: `<where/>${META}`,
            binds: '<bind nodeset="/data/where" type="geopoint"/>',
            body: input('where'),
        });
        const record = (place: string) => ({
            xml: `<data id="test"><where>${place}</where><meta><instanceID>uuid:1</instanceID></meta></data>`,
        });
        expect(await finished({ xform, options: { record: record('0 0 0 0') } })).toContain('<where/>');
        expect(await finished({ xform, options: { record: record('0 1 0 0') } })).toContain(
            '<where>0.0 1.0 0.0 0.0<',
        );
    });
});

describe('what is lost when a finished record is changed', () => {
    it('fields that this version of the form does not have', async () => {
        const xform = form({ data: `<pick/>${META}`, body: input('pick') });
        const record = `<data id="test"><pick>a</pick><gone>x</gone><meta><instanceID>uuid:1</instanceID></meta></data>`;
        const xml = await finished({ xform, options: { record: { xml: record } } });
        expect(xml).toContain('<pick>a</pick>');
        expect(xml).not.toContain('gone');
    });
});

it('an answer that did not apply is lost when its choice has left the list before it applies again', async () => {
    const xform = form({
        data: `<ask/><who/>${META}`,
        binds: `<bind nodeset="/data/who" relevant="/data/ask = 'yes'"/>`,
        body: `${input('ask')}<select1 ref="/data/who"><label>who</label><item><label>Two</label><value>h2</value></item></select1>`,
    });
    const xml = `<data id="test"><ask>no</ask><who>h1</who><meta><instanceID>uuid:1</instanceID></meta></data>`;
    const got = await browser.page.evaluate(
        async ({ xform, xml }) => {
            const { engine } = globalThis.tools;
            const draft = { xml, at: '/data/ask', language: '', files: [] };
            const session = await engine.createSession(await engine.loadForm({ xform }), {
                mode: 'new',
                draft,
            });
            const [ask, who] = ['ask', 'who'].map((path) => session.find(path));
            if (ask?.kind !== 'question' || ask.type !== 'text' || who?.kind !== 'question') return null;
            ask.setValue('yes');
            return [who.relevant, who.answered];
        },
        { xform, xml },
    );
    expect(got).toEqual([true, false]);
});

describe('what comes out plainer than in ODK Collect', () => {
    it('labels of a file by language: they stay in the form’s own language', async () => {
        const files = {
            'itemsets.csv':
                '"list_name","name","label::English (en)","label::Bangla (bn)"\n"v","a","North","উত্তর"\n',
        };
        const translation = (lang: string, more: string) =>
            `<translation lang="${lang}"${more}><text id="x"><value>${lang}</value></text></translation>`;
        const xform = form({
            data: `<pick/>${META}`,
            model: `<itext>${translation('English (en)', '')}${translation('Bangla (bn)', ' default="true()"')}</itext>`,
            body: `<input ref="/data/pick" query="instance('v')/root/item"><label ref="jr:itext('x')"/></input>`,
        });
        expect(await choices({ xform, files, options: { language: 'Bangla (bn)' } })).toEqual(['উত্তর']);
        expect(await choices({ xform, files, options: { language: 'English (en)' } })).toEqual(['উত্তর']);
    });

    it('several label columns in search(): only the first is shown', async () => {
        const xform = form({
            data: `<pick/>${META}`,
            body: `<select1 ref="/data/pick" appearance="search('a')"><label>x</label><item><label>title, place</label><value>code</value></item></select1>`,
        });
        expect(await choices({ xform, files: { 'a.csv': 'code,title,place\n1,One,Here\n' } })).toEqual([
            'One',
        ]);
    });

    it('names of months and days are in English in every language', async () => {
        const xml = await finished({ xform: calculation("format-date('2026-12-26', '%a %e %b')") });
        expect(xml).toContain('<c>Sat 26 Dec</c>');
    });

    it('other apps, printers and the sound recorded in the background are left to the screens', async () => {
        const xform = form({
            data: `<one/><two/><sound/>${META}`,
            binds: '<bind nodeset="/data/sound" type="binary"/>',
            model: '<odk:recordaudio event="odk-instance-load" ref="/data/sound" odk:quality="low"/>',
            body:
                '<input ref="/data/one" appearance="ex:org.example.app(a=1)"><label>1</label></input>' +
                '<input ref="/data/two" appearance="printer:org.example.print"><label>2</label></input>',
        });
        const got = await browser.page.evaluate(async (xform) => {
            const { engine } = globalThis.tools;
            const definition = await engine.loadForm({ xform });
            const session = await engine.createSession(definition, { mode: 'new' });
            const [one, two] = session.nodes.map((n) => n.appearance);
            return [one?.external, two?.printer, definition.recordAudio];
        }, xform);
        expect(got).toEqual([
            'ex:org.example.app(a=1)',
            'printer:org.example.print',
            { field: 'sound', quality: 'low' },
        ]);
    });
});

it('a repeat has at most 1,000 entries when an answer says how many', async () => {
    const xform = form({
        data: `<n>1200</n><hh><name/></hh>${META}`,
        binds: '<bind nodeset="/data/n" type="int"/>',
        body: `${input('n')}<group ref="/data/hh"><repeat nodeset="/data/hh" jr:count="/data/n">${input('hh/name')}</repeat></group>`,
    });
    expect((await finished({ xform })).match(/<hh>/g)).toHaveLength(1000);
});

it('the form’s own ODK encryption key is read but not used', async () => {
    const xform = form({
        data: `<name>secret</name>${META}`,
        model: '<submission base64RsaPublicKey="AAAA"/>',
        body: input('name'),
    });
    const key = await browser.page.evaluate(
        async (xform) => (await globalThis.tools.engine.loadForm({ xform })).encryptionKey,
        xform,
    );
    expect(key).toBe('AAAA');
    expect(await finished({ xform })).toContain('<name>secret</name>');
});
