// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import type { MailOut } from '../../src/lib/api/types.gen';
import { inspect, LOOKS, words } from './looks';
import { Postbox, sendThrough } from './postbox';
import { OWNER, Server, Someone, test } from './site';

// Everything about e-mail in several sizes, languages and colours; see looks.ts.

interface Town {
    owner: Someone;
    /** Never had a password. */
    mina: string;
    /** Has one. */
    karim: string;
    /** Had one until somebody ended it. */
    shila: string;
    /** May change the settings of the site, and nothing else. */
    helper: Someone;
}

const it = test.extend<object, { town: Town }>({
    town: [
        // eslint-disable-next-line no-empty-pattern
        async ({}, use) => {
            const [server, box] = await Promise.all([Server.start(), Postbox.open()]);
            await server.setUp();
            const owner = await Someone.enter(server, OWNER.email, OWNER.password);
            await sendThrough(owner, box);
            const mina = await owner.person({ name: 'মিনা রায় চৌধুরী', email: 'mina.roy@example.org' });
            const karim = await owner.colleague({
                name: 'Karim Ali',
                email: 'karim.ali.of.the.field.office@example.org',
            });
            const shila = await owner.colleague({ name: 'শীলা বেগম', email: 'shila@example.org' });
            await owner.call('POST /api/v1/people/{person}/link', {
                path: { person: shila.me.id },
                body: { end_old: true },
            });
            const { id } = await owner.call('POST /api/v1/roles', {
                body: { name: 'Caretaker', description: '', scope: 'site', can: ['site.manage'] },
            });
            const roles = [{ role: id, rows: { kind: 'all' } }];
            const helper = await owner.colleague({ name: 'Kamal Uddin', roles });
            await use({ owner, mina: mina.id, karim: karim.me.id, shila: shila.me.id, helper });
            box.close();
            await server.stop();
        },
        { scope: 'worker' },
    ],
});

interface Scene {
    /** True for somebody who is not signed in. */
    stranger?: boolean;
    /** True for somebody who may only change the settings. */
    helper?: boolean;
    at: (t: Town) => string;
    act?: (page: Page, say: (key: string) => string) => Promise<void>;
}

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first();

/** Messages are limited for each person, and there are more looks than that. */
const answer = (page: Page, route: string, body: object) =>
    page.route(route, (r) => r.fulfill({ contentType: 'application/json', body: JSON.stringify(body) }));
const TAKEN = { sent: true, why: '', said: '' };
const REFUSED = {
    sent: false,
    why: 'mail_login',
    said: '535 5.7.8 Username and password not accepted. For more information, ask whoever looks after this server',
};
const UNKNOWN = {
    sent: false,
    why: 'mail_certificate_authority',
    said: 'x509: certificate signed by unknown authority',
};
const trial = (out: object) => async (page: Page, say: (key: string) => string) => {
    await answer(page, '**/api/v1/settings/mail/trial', out);
    await button(page, say('mail_trial_do')).click();
    await page.locator('.ui-banner').first().waitFor();
};
const link = (out?: object) => async (page: Page, say: (key: string) => string) => {
    await button(page, say('link_make')).click();
    await page.locator('dialog code').waitFor();
    if (!out) return;
    await answer(page, '**/link/mail', out);
    await button(page, say('link_mail')).click();
    await page.locator('dialog .ui-banner').waitFor();
};

/** What the server says of its mail server before anybody has named one. */
const UNSET: MailOut = {
    set: false,
    host: '',
    port: 0,
    encryption: '',
    user: '',
    has_password: false,
    from: '',
    name: '',
    address: '',
    sent_at: 0,
    failed_at: 0,
    failed: '',
    waiting: 0,
    revision: 'x',
};

const SCENES: Record<string, Scene> = {
    'mail-settings': { at: () => '/settings/mail' },
    'mail-settings-new': {
        at: () => '/settings/mail',
        act: async (page, say) => {
            // As it is before anybody has set up e-mail, and after the first press.
            await answer(page, '**/api/v1/settings/mail', UNSET);
            await page.reload();
            await button(page, say('save')).click();
            await page.locator('[aria-invalid=true]').first().waitFor();
        },
    },
    'mail-settings-stuck': {
        at: () => '/settings/mail',
        act: async (page) => {
            // Without an address of its own, and with a mail server that does not answer.
            await answer(page, '**/api/v1/settings/mail', {
                ...UNSET,
                set: true,
                host: 'mail.example.org',
                port: 587,
                encryption: 'starttls',
                user: 'survey@example.org',
                has_password: true,
                from: 'survey@example.org',
                failed_at: Date.now() - 300_000,
                failed: 'mail_timeout',
                waiting: 3,
            });
            await page.reload();
            await page.locator('.ui-banner').nth(1).waitFor();
        },
    },
    'mail-trial-sent': { at: () => '/settings/mail', act: trial(TAKEN) },
    'mail-trial-refused': { at: () => '/settings/mail', act: trial(REFUSED) },
    'mail-trial-certificate': { at: () => '/settings/mail', act: trial(UNKNOWN) },
    'mail-settings-helper': { helper: true, at: () => '/settings/mail' },
    'settings-helper': { helper: true, at: () => '/settings' },
    'person-password-ended': { at: (t) => `/people/${t.shila}` },
    'mail-off': {
        at: () => '/settings/mail',
        act: (page, say) => button(page, say('mail_off')).click(),
    },
    'mail-link': { at: (t) => `/people/${t.mina}`, act: link() },
    'mail-link-sent': { at: (t) => `/people/${t.mina}`, act: link(TAKEN) },
    'mail-link-refused': { at: (t) => `/people/${t.mina}`, act: link(REFUSED) },
    'link-end-old': {
        at: (t) => `/people/${t.karim}`,
        act: async (page, say) => {
            await button(page, say('link_new')).click();
            await page.locator('dialog input[type=checkbox]').check();
        },
    },
    'sign-in-mail': { stranger: true, at: () => '/sign-in' },
    'link-spent-mail': { stranger: true, at: () => '/welcome#used-before' },
    forgotten: { stranger: true, at: () => '/forgotten' },
    'forgotten-empty': {
        stranger: true,
        at: () => '/forgotten',
        act: (page, say) => button(page, say('forgot_do')).click(),
    },
    'forgotten-sent': {
        stranger: true,
        at: () => '/forgotten',
        act: async (page, say) => {
            const address = page.locator('form input');
            await address.fill('karim.ali.of.the.field.office@example.org');
            // Not with the mouse: on a busy computer Firefox lost the start of 5 presses in 120 so soon after the page
            // came, and a test then waits for ever. Of 120 with this key it lost none.
            await address.press('Enter');
            await page.getByRole('heading', { name: say('forgot_sent') }).waitFor();
        },
    },
};

for (const [name, scene] of Object.entries(SCENES)) {
    it(name, async ({ town, open }) => {
        it.setTimeout(240_000);
        for (const look of LOOKS) {
            const say = words(look.language ?? 'en', 'common', 'people', 'console');
            const who = scene.stranger ? null : scene.helper ? town.helper : town.owner;
            const page = await open(who, scene.at(town), look, town.owner.site);
            await page.waitForLoadState('networkidle');
            await scene.act?.(page, say);
            await page.waitForTimeout(200);
            await inspect(page, name, look);
            await page.context().close();
        }
    });
}

it('a server without e-mail says whom to ask', async ({ open }) => {
    it.setTimeout(240_000);
    for (const look of LOOKS) await inspect(await open(null, '/forgotten', look), 'forgotten-off', look);
});
