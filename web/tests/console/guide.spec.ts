// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { createServer, request } from 'node:http';
import { type AddressInfo, connect } from 'node:net';
import { fileURLToPath } from 'node:url';
import type { Locator, Page } from '@playwright/test';
import { Village } from './collector';
import { expect, freePort, OWNER, PASSWORD, Server, SITE, Someone, test } from './site';

// Goes the way of the guides in docs/guides/, from a new server to the code for the first phone, and presses only
// what the guide names. With GUIDE_PICTURES=1 it also takes the pictures of the guides; that needs the ports 80 and
// 443, so that the addresses in them look as they do in an office:
//   sudo GUIDE_PICTURES=1 npx playwright test guide.spec.ts

const folder = fileURLToPath(new URL('../../../docs/guides/', import.meta.url));
const guide = ['small-office', 'rented-server']
    .map((name) => readFileSync(`${folder}${name}.md`, 'utf8'))
    .join('\n');
const pictures = !!process.env.GUIDE_PICTURES;
const ADDRESS = '192.168.1.10';

/** What the guide calls a thing on the page, in bold letters. */
function named(name: string): string {
    expect(guide, 'the guide names this').toContain(`**${name}**`);
    return name;
}

const press = (page: Page, name: string) =>
    page
        .getByRole('button', { name: named(name), exact: true })
        .or(page.getByRole('link', { name, exact: true }))
        .first()
        .click();

async function picture(what: Page | Locator, name: string, height?: number): Promise<void> {
    const clip = height ? { clip: { x: 0, y: 0, width: 1100, height } } : {};
    if (pictures) await what.screenshot({ path: `${folder}pictures/${name}.png`, ...clip });
}

/** The network of the office: in it the server's address leads to this computer, and nothing else is there. */
async function network() {
    const proxy = createServer((asked, answer) => {
        const to = new URL(asked.url ?? '');
        if (to.hostname !== ADDRESS) return void answer.writeHead(502).end();
        const on = request(
            {
                host: '127.0.0.1',
                port: to.port || 80,
                method: asked.method,
                path: to.pathname + to.search,
                headers: asked.headers,
            },
            (came) => {
                answer.writeHead(came.statusCode ?? 502, came.headers);
                came.pipe(answer);
            },
        );
        on.on('error', () => answer.destroy());
        asked.pipe(on);
    });
    proxy.on('connect', (asked, socket, head) => {
        const [host, port] = (asked.url ?? '').split(':');
        if (host !== ADDRESS) return void socket.destroy();
        const on = connect(Number(port), '127.0.0.1', () => {
            socket.write('HTTP/1.1 200 OK\r\n\r\n');
            on.write(head);
            on.pipe(socket).pipe(on);
        });
        on.on('error', () => socket.destroy());
        socket.on('error', () => on.destroy());
    });
    await new Promise<void>((ready) => proxy.listen(0, '127.0.0.1', ready));
    return {
        server: `http://127.0.0.1:${(proxy.address() as AddressInfo).port}`,
        close: () => {
            proxy.closeAllConnections();
            proxy.close();
        },
    };
}

test('The guide for a small office leads from a new server to the code for the first phone', async ({
    browser,
}) => {
    test.setTimeout(120_000);
    const main = pictures ? '127.0.0.1:443' : await freePort();
    const page80 = pictures ? '127.0.0.1:80' : await freePort();
    const server = await Server.start(undefined, [
        '--office',
        `${ADDRESS},127.0.0.1`,
        '--listen',
        main,
        '--office-page',
        page80,
    ]);
    server.url = `https://${main}`; // outside the browser the address in the office leads nowhere
    const office = await network();
    const port = (address: string) => (pictures ? '' : `:${address.split(':')[1]}`);
    const look = {
        proxy: { server: office.server },
        reducedMotion: 'reduce',
        locale: 'en-GB',
        timezoneId: 'Asia/Dhaka',
        deviceScaleFactor: 2,
    } as const;
    try {
        const phone = await browser.newPage({
            ...look,
            viewport: { width: 390, height: 780 },
            userAgent:
                'Mozilla/5.0 (Linux; Android 13; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Mobile Safari/537.36',
        });
        await phone.goto(`http://${ADDRESS}${port(page80)}/`);
        await expect(phone.getByRole('link', { name: named('Download the certificate') })).toBeVisible();
        await picture(phone, 'certificate-phone');
        await expect(phone.getByRole('button', { name: named('I have installed it') })).toBeVisible();

        const page = await browser.newPage({
            ...look,
            viewport: { width: 1100, height: 760 },
            ignoreHTTPSErrors: true,
        });
        await page.goto(`https://${ADDRESS}${port(main)}/`);
        await expect(page.getByRole('heading', { name: 'Set up this server' })).toBeVisible();
        await page.getByLabel(named('Set-up code')).fill(await server.setupCode());
        await page.getByLabel('Name of your organisation or site').fill(SITE);
        await page.getByLabel('Your name').fill(OWNER.name);
        await page.getByLabel('E-mail address').fill(OWNER.email);
        await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
        await picture(page, 'set-up');
        await press(page, 'Set up the server');
        await expect(page.getByRole('heading', { name: 'How to begin' })).toBeVisible();

        await press(page, 'Server');
        await press(page, 'Set up backups');
        await press(page, 'Make the code');
        const code = page.locator('.ui-code code');
        await expect(code).toBeVisible();
        await page.getByLabel(/last four/).fill((await code.innerText()).trim().slice(-4));
        await picture(page, 'backup-code');
        await press(page, 'Use this code');
        await expect(page.getByText('Read again, and the database put back once')).toBeVisible();
        await picture(page, 'backups', 290);

        await press(page, 'Server');
        await expect(page.getByRole('link', { name: named('See the backups') })).toBeVisible();
        await press(page, 'Notice to print');
        await expect(page.getByRole('article')).toContainText(ADDRESS);
        await expect(page.getByText('The backup is ready')).toBeHidden(); // it goes away by itself
        await picture(page.getByRole('article'), 'notice');

        // The project, its form and a collector are the subject of the pages themselves, not of this guide.
        const owner = await Someone.enter(server, OWNER.email, PASSWORD);
        const village = await Village.found(owner, 'Household visits');
        const roles = [{ role: 'collector', rows: { kind: 'all' as const } }];
        await owner.person({ name: 'Rina Das', roles }, village.project);
        await page.goto(`https://${ADDRESS}${port(main)}/projects/${village.project}/devices`);
        await press(page, 'Connect devices');
        await page.getByRole('checkbox', { name: /Rina Das/ }).check();
        await press(page, 'Make 1 code');
        await expect(page.locator('.c-card')).toContainText('Rina Das');
        await picture(page.locator('.c-card'), 'phone-code');

        await page.locator('.c-account').getByRole('button').click();
        await page.getByText(named('My account'), { exact: true }).click();
        await expect(page.getByText(named('Add a second step')).first()).toBeVisible();
    } finally {
        for (const context of browser.contexts()) await context.close();
        office.close();
        await server.stop();
    }
});
