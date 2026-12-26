// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The whole way of a record through a real browser: join, fill in, lose the connection, lock, close
// the page, send, and be wiped. The server is the one of the other tests and runs in Node.
import { type Page, expect, test } from '@playwright/test';
import { FakeServer, sha256 } from '../server';

const pin = '482915';

/** Lets the page talk to the server, unless the connection is off. */
async function connect(page: Page, server: FakeServer): Promise<{ on: boolean }> {
    const connection = { on: true };
    await page.route('**/osp/v1/**', async (route) => {
        if (!connection.on) return route.abort('connectionreset');
        const r = route.request();
        const body = r.postDataBuffer() ?? Buffer.alloc(0);
        const reply = await server.handle(r.method(), r.url(), new Headers(await r.allHeaders()), body);
        await route.fulfill({
            status: reply.status,
            headers: reply.headers ?? {},
            ...(reply.body !== undefined && { body: Buffer.from(reply.body as never) }),
        });
    });
    return connection;
}

test('a record goes from the form to the server', async ({ page, baseURL }) => {
    test.slow();
    const clock = {
        get now() {
            return Date.now();
        },
    };
    const server = await FakeServer.start(clock, baseURL);
    const list = [{ name: 'people.csv', list: 'list-1' }];
    server.addForm('form-1', { attachments: list });
    server.put('list', 'list-1', { project: 'p', name: 'people', title: 'People', properties: ['age'] });
    for (let n = 0; n < 1500; n++) {
        server.put('entity', `row-${n}`, {
            list: 'list-1',
            uuid: `person-${n}`,
            label: `Person ${n}`,
            version: 1,
            data: { age: '30' },
        });
    }
    const errors: string[] = [];
    page.on('pageerror', (e) => {
        // WebKit reports a request that begins while the page is being reloaded, although the app
        // catches it like any other that fails.
        if (!/cannot load http.* due to access control checks/s.test(String(e))) errors.push(String(e));
    });
    const connection = await connect(page, server);
    await page.goto('/');

    // Joining, with the slow PIN check and the real pauses between the probes.
    const joined = await page.evaluate(
        async ({ link, pin }) => {
            const { Device, readLink } = window.device;
            const device = new Device({ version: '0.1.0', language: () => 'bn' });
            const { id } = await device.enrol(readLink(link));
            const engine = await device.createVault(id, pin);
            const state = await engine.sendNow();
            const [form] = await engine.vault.library.forms();
            const csv = await (await engine.vault.library.attachment('form-1-v1', 'people.csv'))?.text();
            return {
                state: { ...state, progress: null },
                ready: form?.ready,
                rows: csv?.split('\r\n').length,
            };
        },
        { link: server.link(server.newCode()), pin },
    );
    expect(joined).toMatchObject({ ready: 'form-1-v1', rows: 1502, state: { error: null, locked: false } });

    // A record with a photo and a video, finished without a connection. Then the page is closed.
    connection.on = false;
    const made = await page.evaluate(async () => {
        const device = new window.device.Device({ version: '0.1.0', language: () => 'bn' });
        const [person] = await device.people();
        const engine = await device.engine(person?.id ?? '');
        await engine.vault.unlock('482915');
        const id = await engine.vault.records.create({
            form: 'form-1',
            version: 'form-1-v1',
            instance: 'uuid:1',
            xml: '<data>রহিমা</data>',
            title: 'Rahima',
        });
        const video = new Uint8Array(6 << 20).map((_, i) => i % 253);
        await engine.vault.files.add(id, 'photo.jpg', 'image/jpeg', new Blob(['photo']));
        await engine.vault.files.add(id, 'video.mp4', 'video/mp4', new Blob([video]));
        await engine.finalise(id);
        const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', video));
        return [...digest].map((b) => b.toString(16).padStart(2, '0')).join('');
    });
    await page.reload();

    // Locked, and the connection is back: it is sent by itself.
    connection.on = true;
    const sent = await page.evaluate(async () => {
        const device = new window.device.Device({ version: '0.1.0', language: () => 'bn' });
        await device.start();
        const [person] = await device.people();
        const engine = await device.engine(person?.id ?? '');
        let most = 0;
        await new Promise<void>((resolve) => {
            engine.subscribe((s) => {
                most = Math.max(most, s.unsent);
                if (most > 0 && s.unsent === 0) resolve();
            });
            // On a fair connection a large file would take minutes; the person is in a hurry.
            setTimeout(() => void engine.sendNow(), 6000);
        });
        return { most, locked: engine.state.locked };
    });
    expect(sent).toEqual({ most: 1, locked: true });
    const got = server.records.get('uuid:1');
    expect(got?.xml).toBe('<data>রহিমা</data>');
    expect(got?.files.map((f) => [f.name, sha256(f.bytes)])).toEqual([
        ['photo.jpg', sha256('photo')],
        ['video.mp4', made],
    ]);
    expect(server.stored).toEqual(['uuid:1']);

    // Lost: the administrator wipes the device, which is still locked.
    server.order('c-1', { type: 'wipe' });
    await page.reload();
    const left = await page.evaluate(async () => {
        const device = new window.device.Device({ version: '0.1.0', language: () => 'bn' });
        await device.start();
        while ((await device.people()).length > 0) await new Promise((r) => setTimeout(r, 200));
        // The database is deleted a moment after the person has gone from the list.
        for (;;) {
            const names = (await indexedDB.databases()).map((d) => d.name);
            if (names.length === 1) return names;
            await new Promise((r) => setTimeout(r, 200));
        }
    });
    expect(left).toEqual(['obhijatra']);
    expect(errors).toEqual([]);
});
