// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The whole way of the data, between a real device and the real server: join, fetch the forms, work
// without a connection, send over one that breaks, be asked by the office to correct a record, do it,
// and be wiped. How to run it is in playwright.config.ts.
import { fileURLToPath } from 'node:url';
import { type Browser, expect, test } from '@playwright/test';
import { build } from 'vite';
import { Field } from '../unit/device/field';
import { byHand } from './by-hand';
import { Office, Road, conformanceForm, program, workshop } from './office';
import { Work, picture } from './work';

const here = (path: string) => fileURLToPath(new URL(path, import.meta.url));

/** A form with a photo. */
const visitForm = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
    xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
    <h:head><h:title>Home visit</h:title><model>
        <instance><data id="home-visit" version="1"><name/><age/><photo/>
            <meta><instanceID/><instanceName/></meta></data></instance>
        <bind nodeset="/data/name" type="string" required="true()"/>
        <bind nodeset="/data/age" type="int"/>
        <bind nodeset="/data/photo" type="binary"/>
        <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
        <bind nodeset="/data/meta/instanceName" type="string" calculate=" /data/name "/>
    </model></h:head>
    <h:body>
        <input ref="/data/name"><label>Name</label></input>
        <input ref="/data/age"><label>Age</label></input>
        <upload ref="/data/photo" mediatype="image/*"><label>Photo</label></upload>
    </h:body>
</h:html>`;

type Step = {
    [K in keyof Work]: Work[K] extends (...input: never[]) => Promise<unknown> ? K : never;
}[keyof Work];

/** Somebody with a device: does a step, or closes the app in the middle of nowhere. */
interface Collector {
    do<K extends Step>(step: K, ...input: Parameters<Work[K]>): Promise<Awaited<ReturnType<Work[K]>>>;
    closeApp(): Promise<void>;
}

/** What she does, whatever device she has. */
type Way = (connect: (road: Road) => Promise<Collector>) => Promise<void>;

const { folder, clear } = workshop();
let bin = '';

test.describe.configure({ mode: 'default', timeout: 180_000 });

test.beforeAll(async () => {
    test.setTimeout(300_000);
    bin = program(folder);
    await build({
        configFile: false,
        logLevel: 'error',
        root: here('./page'),
        resolve: { alias: { '@': here('../../src') } },
        // As in ../../vite.config.ts.
        build: {
            outDir: `${folder}/pages`,
            target: ['chrome107', 'edge107', 'firefox104', 'safari16.4'],
            chunkSizeWarningLimit: 2000,
        },
        worker: { format: 'es' },
    });
});

test.afterAll(clear);

/**
 * The server answers at most 60 requests of a device at once, and 20 a second after that (section 8 of
 * contracts/osp-v1.md). Nobody presses "Send now" as quickly as this test does on a fast computer, so it
 * gives the server a moment.
 */
const aMoment = (seconds: number) => new Promise((done) => setTimeout(done, 1000 * seconds));

/** Presses "Send now" until there is nothing left to do, and says how often that was. */
async function sendAll(her: Collector): Promise<number> {
    for (let tries = 1; ; tries++) {
        const state = await her.do('send');
        if (state.unsent === 0 && state.error === null && state.formFilesMissing === 0) return tries;
        expect(tries, JSON.stringify(state)).toBeLessThan(100);
        if (state.error === 'busy') await aMoment(1);
    }
}

async function withOffice(work: (office: Office, road: Road) => Promise<void>): Promise<void> {
    const road = await Road.start(`${folder}/pages`);
    const office = await Office.open(bin, folder, road);
    try {
        await work(office, road);
    } finally {
        await office.close();
    }
}

const theWholeWay: Way = (connect) =>
    withOffice(async (office, road) => {
        const trees = await office.list('trees', ['tree_name', 'height']);
        const old = { label: 'Old oak', data: { tree_name: 'Old oak', height: '12' } };
        await office.call(`POST /lists/${trees}/rows`, old);
        const file = [{ name: 'trees.csv', list: trees }];
        const homes = await office.form('Home visit', visitForm);
        await office.form('New tree', conformanceForm('entity-new'));
        const visits = await office.form('Visit a tree', conformanceForm('entity-change'), file);
        const rina = await office.collector('Rina Das');
        const her = await connect(road);

        // Joining with a typed code: first she compares the fingerprint, then the code is sent.
        const found = await her.do('find', road.url, rina.code);
        const hello = (await (await fetch(`${road.server}/osp/v1/hello`)).json()) as {
            fingerprints: string[];
        };
        expect(found).toMatchObject({ name: 'Gaibandha field office', early: 'not_compared' });
        expect(hello.fingerprints.some((f) => f.startsWith(found.fingerprint))).toBe(true);
        road.bad(true);
        await her.do('join', found.link);
        await sendAll(her);
        expect(await her.do('forms')).toEqual([
            { name: 'Home visit', ready: true },
            { name: 'New tree', ready: true },
            { name: 'Visit a tree', ready: true },
        ]);

        // Without a connection: a tree that was registered a moment ago can be visited.
        road.open = false;
        await her.do('record', 'New tree', { name: 'Young palm', height: '2', keep: 'Yes' });
        const [head, ...before] = await her.do('table', 'Visit a tree', 'trees.csv');
        expect(head).toBe('name,label,__version,__trunkVersion,__branchId,tree_name,height');
        expect(before.map((l) => l.split(',')[1])).toEqual(['Old oak', 'Young palm 2 m']);
        await her.do('record', 'Visit a tree', { tree: 'Young palm 2 m', height: '3' });
        await her.do('record', 'Visit a tree', { tree: 'Old oak', height: '13' });
        const size = 1_500_000;
        const home = await her.do('record', 'Home visit', {
            name: 'রহিমা',
            age: '41',
            photo: { picture: size },
        });
        expect(await her.do('send')).toMatchObject({ unsent: 4, attention: 0, error: 'no_connection' });
        await her.closeApp();
        expect(await her.do('open')).toBe('Rina Das');

        // The connection is back, but four of ten requests are lost.
        road.open = true;
        road.bad(true);
        const lost = { ...road.happened };
        const tries = await sendAll(her);
        expect(tries).toBeGreaterThan(1);
        expect(road.happened['is cut'] - lost['is cut']).toBeGreaterThan(1);
        expect(road.happened['gets no answer'] - lost['gets no answer']).toBeGreaterThan(1);
        const states = (await her.do('records')).map((r) => [r.state, r.reason]);
        expect(states).toEqual(Array(4).fill(['sent', '']));

        // Everything is there once, whole, and the list has moved on.
        const [record, ...others] = await office.records(homes);
        expect([record, others]).toMatchObject([{ title: 'রহিমা', files: 1, files_missing: 0 }, []]);
        expect((await office.records(visits)).length).toBe(2);
        const got = (await office.call(`GET /submissions/${record?.id}`)) as { files: { name: string }[] };
        const [photo] = got.files;
        const bytes = async (revision: number) => {
            const path = `/submissions/${record?.id}/files/${encodeURIComponent(photo?.name ?? '')}`;
            const answer = await office.fetch(`GET ${path}?revision=${revision}`);
            return Buffer.from(await answer.arrayBuffer());
        };
        expect((await bytes(1)).equals(picture(size))).toBe(true);
        const onServer = (await office.rows(trees)).map((r) => [r.label, r.version, r.data, r.conflict]);
        expect(new Map(onServer.map(([label, ...r]) => [label, r]))).toEqual(
            new Map<unknown, unknown[]>([
                ['Old oak', [2, { tree_name: 'Old oak', height: '13' }, false]],
                ['Young palm 2 m', [2, { tree_name: 'Young palm', height: '3' }, false]],
            ]),
        );
        // The device shows what she did. Once the server says that it has dealt with the changes, these
        // are the server's own rows; a server that does not say so leaves hers on top.
        road.bad(false);
        await her.do('send');
        const dealtWith = (await her.do('records')).every((r) => r.lists === 'done');
        const after = (await her.do('table', 'Visit a tree', 'trees.csv')).slice(1);
        expect(after.map((l) => l.split(',').toSpliced(4, 1).slice(1).join())).toEqual([
            `Old oak,2,${dealtWith ? 2 : 1},Old oak,13`,
            `Young palm 2 m,2,${dealtWith ? 2 : ''},Young palm,3`,
        ]);

        // The office has a question. She sees it, and corrects the age; the photo does not go again.
        const note = 'Is she really 41?';
        await office.call(`POST /submissions/${record?.id}/review`, {
            revision: 1,
            state: 'has_issues',
            note,
        });
        await sendAll(her);
        const asked = (await her.do('records')).find((r) => r.id === home);
        expect(asked).toMatchObject({ review: 'has_issues', note, mayCorrect: true });
        const sent = road.sent;
        await her.do('record', 'Home visit', { age: '14' }, home);
        road.bad(true);
        await sendAll(her);
        expect(road.sent - sent).toBeLessThan(100_000);
        const corrected = await office.records(homes);
        expect(corrected).toMatchObject([{ id: record?.id, revision: 2, conflict: false, files: 1 }]);
        expect((await bytes(2)).equals(picture(size))).toBe(true);
        const xml = await (await office.fetch(`GET /submissions/${record?.id}/xml?revision=2`)).text();
        expect(xml).toContain('<age>14</age>');

        // She leaves. What she had finished is still sent, and then nothing is left on the device.
        road.bad(false);
        road.open = false;
        await her.do('record', 'Home visit', { name: 'শেষ', photo: { picture: 1000 } });
        await office.call(`POST ${await office.device()}/commands`, { type: 'wipe' });
        road.open = true;
        await aMoment(3);
        await her.do('send').catch(() => {});
        await expect.poll(() => her.do('people'), { timeout: 60_000 }).toBe(0);
        expect((await office.records(homes)).length).toBe(2);
    });

/**
 * She has a record that was sent, one that was finished and a draft, when the server breaks and is set
 * up again from a copy that is older than all of them, and than her connection.
 */
const theRestoredServer: Way = (connect) =>
    withOffice(async (office, road) => {
        const homes = await office.form('Home visit', visitForm);
        const rina = await office.collector('Rina Das');
        await office.backUp();
        const her = await connect(road);
        const join = async (code: string) => her.do('join', (await her.do('find', road.url, code)).link);
        await join(rina.code);
        await sendAll(her);
        await her.do('record', 'Home visit', { name: 'Sent before', photo: { picture: 1000 } });
        await sendAll(her);
        const size = 700_000;
        await her.do('record', 'Home visit', { name: 'Finished before', photo: { picture: size } });
        await her.do('draft', 'Home visit', { name: 'Begun before', photo: { picture: 2000 } });

        await office.restore();
        expect(await her.do('send')).toMatchObject({ refused: 'unknown_device', unsent: 1 });
        await join((await office.newCode(rina.person)).code);
        road.bad(true);
        await sendAll(her);
        road.bad(false);
        // What was finished arrives without a question to her. For the rest she types her old PIN.
        expect(await office.records(homes)).toMatchObject([
            { title: 'Finished before', files: 1, files_missing: 0 },
        ]);
        expect(await her.do('earlier')).toEqual([
            { name: 'Rina Das', account: 'same', canOpen: true, waiting: 0, drafts: 1 },
        ]);
        await her.do('bringOver');
        expect(await her.do('earlier')).toEqual([]);
        expect(await her.do('people')).toBe(1);
        // What the server has lost goes once more by itself.
        await sendAll(her);
        const all = (await her.do('records')).map((r) => [r.title, r.state]);
        expect(all.sort()).toEqual([
            ['Begun before', 'draft'],
            ['Finished before', 'sent'],
            ['Sent before', 'sent'],
        ]);
        const arrived = (await office.records(homes)).map((r) => [r.title, r.files_missing]);
        expect(arrived.sort()).toEqual([
            ['Finished before', 0],
            ['Sent before', 0],
        ]);
    });

/** The device layer in a page, with the form engine. */
async function inPage(browser: Browser, way: Way): Promise<'done' | 'browser crashed'> {
    const context = await browser.newContext();
    const page = await context.newPage();
    const errors: string[] = [];
    let crashed = false;
    page.on('pageerror', (e) => {
        // WebKit reports a request that begins while the page is being reloaded, although the app
        // catches it like any other that fails.
        if (!/cannot load http.* due to access control checks/s.test(String(e))) errors.push(String(e));
    });
    page.on('console', (m) => {
        crashed ||= /WebKit encountered an internal error/.test(m.text());
        if (m.type() === 'error' && !/Failed to load resource/.test(m.text())) errors.push(m.text());
    });
    try {
        await way(async (road) => {
            const load = async () => {
                await page.goto(road.url);
                await page.waitForFunction(() => 'work' in window);
            };
            await load();
            return {
                do: (step, ...input) =>
                    page.evaluate(
                        ([step, input]) =>
                            (window.work[step] as (...a: unknown[]) => Promise<never>)(...input),
                        [step, input] as const,
                    ),
                closeApp: load,
            };
        });
        expect(errors).toEqual([]);
        return 'done';
    } catch (e) {
        if (crashed) return 'browser crashed';
        throw e;
    } finally {
        await context.close();
    }
}

/**
 * The library with which Playwright's WebKit for Linux talks to servers (libsoup) sometimes crashes when
 * a connection is cut. Everything the page had stored is gone then, and nothing can be learnt from
 * going on. Only then the whole way is gone again.
 */
async function withBrowser(browser: Browser, way: Way): Promise<void> {
    for (let tries = 1; (await inPage(browser, way)) !== 'done'; tries++) {
        test.info().annotations.push({ type: 'the browser crashed', description: `try ${tries}` });
        expect(tries, 'crashes of the browser').toBeLessThan(5);
        test.setTimeout(test.info().timeout + 180_000);
    }
}

test('in a browser', ({ browser }) => withBrowser(browser, theWholeWay));

test('in a browser, a server that was set up again from a backup', ({ browser }) =>
    withBrowser(browser, theRestoredServer));

/** The made-up tabs of the unit tests, on a real connection. */
async function inNode(): Promise<Collector> {
    const f = await Field.empty();
    f.world.now = Date.now();
    f.world.network = (_tab, url, init) => fetch(url, init);
    const work = new Work(() => f.device, byHand);
    return {
        do: (step, ...input) => f.do(() => (work[step] as (...a: unknown[]) => Promise<never>)(...input)),
        closeApp: async () => f.newTab(),
    };
}

test.describe('in Node', () => {
    test.skip(({ browserName }) => browserName !== 'chromium', 'Node is the same whatever the browser');

    test('the whole way', () => theWholeWay(inNode));

    test('a server that was set up again from a backup', () => theRestoredServer(inNode));

    test('a device that was taken off the list still hands in what was finished', () =>
        withOffice(async (office, road) => {
            const homes = await office.form('Home visit', visitForm);
            const rina = await office.collector('Rina Das');
            const her = await inNode();
            const join = async (code: string) => her.do('join', (await her.do('find', road.url, code)).link);
            await join(rina.code);
            await sendAll(her);
            road.open = false;
            await her.do('record', 'Home visit', { name: 'Finished before', photo: { picture: 500_000 } });
            await office.call(`DELETE ${await office.device()}`);
            road.open = true;
            road.bad(true);
            for (let tries = 0; (await her.do('send')).unsent > 0; tries++) expect(tries).toBeLessThan(100);
            road.bad(false);
            expect(await her.do('send')).toMatchObject({ refused: 'device_revoked', unsent: 0 });
            expect(await office.records(homes)).toEqual([]);
            const aside = await office.records(homes, { quarantined: 'only' });
            expect(aside).toMatchObject([
                { title: 'Finished before', quarantine: 'device_revoked', files: 1 },
            ]);

            // With a new code she goes on where she was.
            await join((await office.newCode(rina.person)).code);
            await sendAll(her);
            await her.do('record', 'Home visit', { name: 'Finished after', photo: { picture: 1000 } });
            await sendAll(her);
            expect(await office.records(homes)).toMatchObject([{ title: 'Finished after' }]);
            // What she had sent before comes along once she types her old PIN.
            expect(await her.do('earlier')).toMatchObject([{ canOpen: true, waiting: 0, drafts: 0 }]);
            await her.do('bringOver');
            expect(await her.do('people')).toBe(1);
            const all = (await her.do('records')).map((r) => [r.title, r.state]);
            expect(all.sort()).toEqual([
                ['Finished after', 'sent'],
                ['Finished before', 'sent'],
            ]);
        }));

    /** Rina has joined and has the form. */
    async function start(office: Office, road: Road) {
        const homes = await office.form('Home visit', visitForm);
        const rina = await office.collector('Rina Das');
        const her = await inNode();
        const join = async (code: string) => her.do('join', (await her.do('find', road.url, code)).link);
        await join(rina.code);
        await sendAll(her);
        const visit = (name: string) => her.do('record', 'Home visit', { name, photo: { picture: 1000 } });
        const arrived = async () => (await office.records(homes)).map((r) => r.title).sort();
        return { rina, her, join, visit, arrived };
    }
    const fingerprints = async (road: Road) =>
        ((await (await fetch(`${road.server}/osp/v1/hello`)).json()) as { fingerprints: string[] })
            .fingerprints;

    test('a backup older than what was sent, but not than the connection', () =>
        withOffice(async (office, road) => {
            const { her, visit, arrived } = await start(office, road);
            await visit('One');
            await sendAll(her);
            await office.backUp();
            for (const name of ['Two', 'Three']) {
                await visit(name);
                await sendAll(her);
            }
            await office.restore();
            await sendAll(her);
            await sendAll(her);
            await office.signIn(); // whoever was signed in before a restore is not any more
            expect(await arrived()).toEqual(['One', 'Three', 'Two']);
            await visit('Four');
            await sendAll(her);
            expect(await arrived()).toEqual(['Four', 'One', 'Three', 'Two']);
        }));

    test('new signing keys, also twice while the device is away', () =>
        withOffice(async (office, road) => {
            const { her, visit, arrived } = await start(office, road);
            office.command('change-signing-key');
            expect(await fingerprints(road)).toHaveLength(2);
            road.bad(true);
            await visit('One');
            await sendAll(her);
            await her.closeApp();
            await her.do('open');
            road.bad(false);
            await sendAll(her);

            road.open = false;
            await visit('Away');
            office.command('change-signing-key');
            office.command('change-signing-key');
            road.open = true;
            await sendAll(her);
            await visit('Back');
            await sendAll(her);
            expect(await arrived()).toEqual(['Away', 'Back', 'One']);
            const states = (await her.do('records')).map((r) => [r.state, r.reason]);
            expect(states).toEqual(Array(3).fill(['sent', '']));

            // Somebody new, with a code made now.
            const mina = await office.collector('Mina Roy');
            const another = await inNode();
            await another.do('join', (await another.do('find', road.url, mina.code)).link);
            await sendAll(another);
        }));

    test('a stolen signing key: every device connects again, and nothing finished is lost', () =>
        withOffice(async (office, road) => {
            const { rina, her, join, visit, arrived } = await start(office, road);
            road.open = false;
            await visit('Finished before');
            office.command('change-signing-key', '--stolen');
            road.open = true;
            await her.do('send').catch(() => {});
            await join((await office.newCode(rina.person)).code);
            await sendAll(her);
            await visit('After');
            await sendAll(her);
            await expect
                .poll(async () => {
                    await her.do('send');
                    return arrived();
                })
                .toEqual(['After', 'Finished before']);
        }));
});
