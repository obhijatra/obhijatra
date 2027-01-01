// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import AxeBuilder from '@axe-core/playwright';
import { X509Certificate } from 'node:crypto';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { Browser, BrowserContextOptions, Page } from '@playwright/test';
import { Phone } from '../collect/app';
import { visitForm } from '../collect/forms';
import { Event } from '../live/event';
import { publish } from './phone';
import { expect, freePort, OWNER, Server, SIZES, Someone, test as base } from './site';

// A server in an office without internet. A device that has installed its certificate is one here that accepts every
// certificate: browsers in tests cannot install any.

interface Office {
    server: Server;
    /** Where the page about the certificate is. */
    page: string;
    device: (more?: BrowserContextOptions) => Promise<Page>;
}

const test = base.extend<{ office: Office }>({
    office: async ({ browser }, use) => {
        const [main, page] = await Promise.all([freePort(), freePort()]);
        const server = await Server.start(undefined, [
            '--office',
            '127.0.0.1',
            '--listen',
            main,
            '--office-page',
            page,
        ]);
        await use({ server, page: `http://${page}`, device: (more) => device(browser, more) });
        await server.stop();
    },
});

async function device(browser: Browser, more: BrowserContextOptions = {}): Promise<Page> {
    const context = await browser.newContext({ reducedMotion: 'reduce', ...more });
    const page = await context.newPage();
    page.on('pageerror', (e) => expect(e.message, 'an error on the page').toBe(''));
    return page;
}

/** The browser of a device that has installed the certificate. */
const KNOWN = { ignoreHTTPSErrors: true };

const ANDROID =
    'Mozilla/5.0 (Linux; Android 13; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Mobile Safari/537.36';

test('A new phone in an office without internet finds out how to install the certificate', async ({
    office,
}, info) => {
    const page = await office.device({ userAgent: ANDROID, viewport: SIZES.phone });
    await page.goto(`${office.page}/collect/`);
    await expect(page.getByRole('heading', { name: 'Let this device recognise the server' })).toBeVisible();
    await expect(page.getByLabel('This device is')).toHaveValue(/.*/);
    await expect(page.getByText('type: CA certificate')).toBeVisible();

    const fetched = await page.request.get(
        new URL(
            (await page.getByRole('link', { name: 'Download the certificate' }).getAttribute('href'))!,
            page.url(),
        ).href,
    );
    expect(fetched.headers()['content-type']).toBe('application/x-x509-ca-cert');
    const certificate = new X509Certificate(await fetched.body());
    expect(certificate.ca).toBe(true);
    expect(certificate.subject).toBe('CN=Obhijatra 127.0.0.1');

    // Installing it did not work, or was not done.
    await page.getByRole('button', { name: 'I have installed it' }).click();
    await expect(page.getByText('This device does not know the server yet')).toBeVisible();
    await expect(page.getByText('compare the SHA-256 fingerprint with the notice')).toBeVisible();
    await page.getByLabel('This device is').selectOption({ label: 'An iPhone or iPad' });
    await expect(page.getByText('Switch Obhijatra 127.0.0.1 on')).toBeVisible();
    await expect(page.getByText('type: CA certificate')).toBeHidden();
    expect((await new AxeBuilder({ page: page as never }).analyze()).violations).toEqual([]);
    await page.screenshot({ path: info.outputPath('office-phone-en.png'), fullPage: true });

    await page.getByRole('radio', { name: 'বাংলা' }).check();
    await expect(page.getByRole('heading', { name: 'ডিভাইসটিকে সার্ভার চিনিয়ে দিন' })).toBeVisible();
    await page.screenshot({ path: info.outputPath('office-phone-bn.png'), fullPage: true });
    await page.context().close();
});

test('Whoever has installed the certificate can still compare it before going on', async ({ office }) => {
    const page = await office.device({ ignoreHTTPSErrors: true });
    // Until they have installed it, the server might as well not be there.
    await page.route(`${office.server.url}/healthz`, (r) => r.abort());
    await page.goto(`${office.page}/collect/?from=paper`);
    await expect(page.getByRole('heading', { name: 'Let this device recognise the server' })).toBeVisible();
    await page.unroute(`${office.server.url}/healthz`);
    await page.getByRole('button', { name: 'I have installed it' }).click();
    await expect(page.getByText('If you have not compared the fingerprint')).toBeVisible();
    expect(page.url()).toBe(`${office.page}/collect/?from=paper`);
    await page.getByRole('link', { name: 'Open Obhijatra' }).click();
    await page.waitForURL(`${office.server.url}/collect/**`);
    await page.context().close();
});

test('The page still leads to a server whose computer got another address', async ({ browser }, info) => {
    const [main, at] = await Promise.all([freePort(), freePort()]);
    const server = await Server.start(undefined, [
        '--office',
        '10.99.99.99',
        '--listen',
        main,
        '--office-page',
        at,
    ]);
    const page = await device(browser, { ignoreHTTPSErrors: true, viewport: SIZES.phone });
    await page.goto(`http://${at}/collect/?from=paper`);
    await expect(page.getByRole('heading', { name: 'The server has another address now' })).toBeVisible();
    await expect(page.getByText('It should be at https://10.99.99.99')).toBeVisible();
    await page.screenshot({ path: info.outputPath('office-moved.png'), fullPage: true });
    await page.getByRole('link', { name: 'Open Obhijatra' }).click();
    await page.waitForURL(`https://${main}/collect/**`);
    await page.context().close();
    await server.stop();
});

test('Every kind of device has its own steps', async ({ office }, info) => {
    const page = await office.device({ viewport: SIZES.desktop, colorScheme: 'dark' });
    await page.goto(office.page);
    const kinds = page.getByLabel('This device is');
    await expect(kinds).toBeVisible();
    for (const label of await kinds.locator('option').allInnerTexts()) {
        await kinds.selectOption({ label });
        const steps = page.getByRole('listitem');
        expect(await steps.count(), label).toBeGreaterThanOrEqual(3);
        for (const text of await steps.allInnerTexts()) expect(text, label).toMatch(/^[A-Z].{8,}/);
    }
    await page.screenshot({ path: info.outputPath('office-desktop-dark.png'), fullPage: true });
    await page.context().close();
});

test('A device that has the certificate goes straight on to the encrypted website', async ({ office }) => {
    const page = await office.device({ ignoreHTTPSErrors: true });
    await page.goto(`${office.page}/collect/?from=paper`);
    await page.waitForURL(`${office.server.url}/collect/**`);
    expect(new URL(office.server.url).protocol).toBe('https:');
    await page.context().close();
});

test('A phone that has the certificate keeps the app, and sends its records to the server in the office', async ({
    office,
    browser,
    browserName,
}) => {
    test.setTimeout(120_000);
    await office.server.setUp();
    const owner = await Someone.enter(office.server, OWNER.email, OWNER.password);
    const { id: project } = await owner.project('Flood survey');
    const form = await publish(owner, project, 'Home visit', visitForm);
    const roles = [{ role: 'collector', rows: { kind: 'all' as const } }];
    const { id: person } = await owner.person({ name: 'Rina Das', roles }, project);
    const { url } = await owner.call('POST /api/v1/projects/{project}/team/{person}/enrolment', {
        path: { project, person },
        body: { hours: 24 },
    });
    expect(url).toContain(`${office.server.url}/collect/`);

    const folder = mkdtempSync(join(tmpdir(), 'obhijatra-phone-'));
    const rina = new Phone(
        browser.browserType(),
        folder,
        { road: office.server },
        {},
        {
            ...KNOWN,
            // Chromium asks once more for the certificate when it puts the app on the device.
            ...(browserName === 'chromium' && { args: ['--ignore-certificate-errors'] }),
        },
    );
    await rina.join(url);
    await rina.keepsApp();
    await rina.visit({ name: 'Rahima Khatun', age: '41', photo: true });
    await rina.sendAll();
    await rina.close();
    rmSync(folder, { recursive: true, force: true });

    const { rows } = await owner.call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form },
        body: { records: {}, limit: 10 },
    });
    expect(rows).toMatchObject([{ title: 'Rahima Khatun', files: 1, files_missing: 0 }]);
});

test('The operator prints a notice with the fingerprint of the certificate', async ({ office }, info) => {
    await office.server.setUp();
    const owner = await Someone.enter(office.server, OWNER.email, OWNER.password);
    const page = await office.device({
        ignoreHTTPSErrors: true,
        baseURL: office.server.url,
        viewport: SIZES.desktop,
        storageState: await owner.http.storageState(),
    });
    await page.goto('/server');
    await expect(page.getByText('The server gets a new one by itself before that.')).toBeVisible();
    await expect(page.getByText(office.page)).toBeVisible();
    await page.screenshot({ path: info.outputPath('server-page.png'), fullPage: true });
    await page.getByRole('link', { name: 'Notice to print' }).click();
    const notice = page.getByRole('article');
    await expect(notice).toContainText(office.page);
    const fetched = await page.request.get(`${office.page}/obhijatra.crt`);
    const right = new X509Certificate(await fetched.body());
    const shown = (await notice.locator('dd').allInnerTexts()).map((x) =>
        x.replace(/[\s:]/g, '').toUpperCase(),
    );
    expect(shown).toEqual([right.fingerprint256, right.fingerprint].map((x) => x.replaceAll(':', '')));
    expect((await new AxeBuilder({ page: page as never }).analyze()).violations).toEqual([]);
    await page.screenshot({ path: info.outputPath('notice.png'), fullPage: true });

    await page.emulateMedia({ media: 'print' });
    await expect(notice).toBeVisible();
    await expect(page.getByRole('button', { name: 'Print' })).toBeHidden();
    await page.screenshot({ path: info.outputPath('notice-print.png'), fullPage: true });
    await page.context().close();
});

test('The host of a live session in an office learns what a phone needs that does not know the server', async ({
    office,
}, info) => {
    await office.server.setUp();
    const owner = await Someone.enter(office.server, OWNER.email, OWNER.password);
    const event = await Event.make(owner);
    await event.add('rating', 'How was the morning session?', { steps: 5, look: 'stars', low: '', high: '' });
    await event.do('open');
    const known = { ignoreHTTPSErrors: true, baseURL: office.server.url, viewport: SIZES.desktop };
    const page = await office.device({ ...known, storageState: await owner.http.storageState() });
    await page.goto(`/projects/${event.project}/live/${event.id}`);
    const how = page.getByRole('region', { name: 'How people join' });
    // The server is not at the port where a browser looks first, so the address is given in full.
    await expect(how).toContainText(`or open ${office.server.url}/live/ and enter`);
    await expect(how).toContainText(`open ${office.page}/live/ first`);
    expect((await new AxeBuilder({ page: page as never }).analyze()).violations).toEqual([]);
    await page.screenshot({ path: info.outputPath('live-in-an-office.png'), fullPage: true });

    // The sheet for the wall says the same.
    await how.getByRole('link', { name: 'Invite people' }).click();
    const sheet = page.getByRole('article', { name: 'Sheet to print' });
    await expect(sheet).toContainText(`Or open ${office.server.url}/live/ and enter`);
    await expect(sheet).toContainText(`open ${office.page}/live/ first`);
    expect((await new AxeBuilder({ page: page as never }).analyze()).violations).toEqual([]);
    await page.emulateMedia({ media: 'print' });
    await page.screenshot({ path: info.outputPath('sheet-in-an-office.png'), fullPage: true });
    await page.emulateMedia({ media: 'screen' });

    const { id } = await owner.call('POST /api/v1/live/{session}/screen', { path: { session: event.id } });
    await page.goto(`/live/screen/#${id}`);
    await expect(page.getByText(`or open ${office.server.url}/live and enter`)).toBeVisible();
    await page.screenshot({ path: info.outputPath('screen-in-an-office.png') });

    // What the host is told to do works, with the code too.
    const phone = await office.device({ ignoreHTTPSErrors: true, viewport: SIZES.phone });
    await phone.goto(`${office.page}/live/#${event.code}`);
    await phone.waitForURL(`${office.server.url}/live/**`);
    await expect(phone.getByText('Village health day')).toBeVisible();
    await phone.context().close();
    await page.context().close();
});

test('The sheet for the wall stays on one page, whatever has to stand on it', async ({
    office,
    browserName,
}, info) => {
    test.skip(browserName !== 'chromium', 'only Chromium makes PDF files in tests');
    await office.server.setUp();
    const owner = await Someone.enter(office.server, OWNER.email, OWNER.password);
    const page = await office.device({
        ignoreHTTPSErrors: true,
        baseURL: office.server.url,
        viewport: SIZES.desktop,
        storageState: await owner.http.storageState(),
    });
    const names = {
        en: 'Training of village health workers and their supervisors in Gaibandha, 2027',
        bn: 'গাইবান্ধার গ্রামীণ স্বাস্থ্যকর্মী ও তাঁদের তত্ত্বাবধায়কদের দুই দিনের প্রশিক্ষণ',
    };
    for (const language of ['en', 'bn'] as const) {
        const event = await Event.make(owner, {
            name: names[language],
            passcode: 'river-boat',
            names: 'off',
            opens_at: Date.now() + 86_400_000,
        });
        await owner.call('PATCH /api/v1/me', { body: { language } });
        await page.goto(`/projects/${event.project}/live/${event.id}/invite`);
        await expect(page.getByRole('article').locator('.h-sheet-small')).toHaveCount(2);
        await expect(page.getByRole('article').getByRole('img')).toBeVisible();
        const pdf = await page.pdf({ path: info.outputPath(`sheet-${language}.pdf`), format: 'A4' });
        expect(pdf.toString('latin1').match(/\/Type\s*\/Page\b/g), language).toHaveLength(1);
    }
    await page.context().close();
});
