// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locator, Page } from '@playwright/test';
import { inspect, LOOKS, words } from './looks';
import { askForPassword, expect, type Look, OWNER, PASSWORD, Server, Someone, test } from './site';
import { totp } from './totp';

// Every page of the console in several sizes, languages and colours; see looks.ts.

interface Town {
    site: Server;
    owner: Someone;
    collector: Someone;
    /** Has a second step, and this is the secret of it. */
    guarded: Someone;
    secret: string;
    /** Adds a second step in one look after the other. */
    renewing: Someone;
    project: string;
    empty: string;
    jahid: string;
    rahima: string;
    role: string;
    link: string;
    /** With a code that opens its backups, a backup, and one that was cut short. */
    saved: Server;
    keeper: Someone;
    /** Servers at their very beginning: one nobody has set up, one with its owner alone. */
    bare: Server;
    young: Server;
    first: Someone;
    /** Asks everybody for a second step. */
    strict: Server;
    asked: Someone;
}

/** A site as it looks after some weeks. Everything in it is made up. */
const it = test.extend<object, { town: Town }>({
    town: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const project = await owner.project('Household survey 2027', {
                description: 'Income, food and health of 1,200 families in Gaibandha and Kurigram',
                colour: 'teal',
            });
            await owner.project('Tube well check', {
                description: 'Water quality in 14 unions',
                colour: 'blue',
            });
            const empty = await owner.project('Boat clinic visits', { colour: 'amber' });
            const old = await owner.project('Flood damage 2026', { colour: 'slate' });
            await owner.put('PUT /api/v1/projects/{project}', {
                path: { project: old.id },
                body: { name: old.name, description: '', colour: 'slate', status: 'archived' },
            });
            const own = await owner.call('POST /api/v1/roles', {
                body: {
                    name: 'District coordinator',
                    description: 'Looks after the supervisors of one district.',
                    scope: 'project',
                    can: ['project.read', 'team.read', 'submission.read', 'form.read'],
                },
            });
            const all = { kind: 'all' };
            const jahid = await owner.person(
                { name: 'Jahid Hasan', roles: [{ role: 'collector', rows: { kind: 'own' } }] },
                project.id,
            );
            const rahima = await owner.person(
                {
                    name: 'Rahima Khatun',
                    email: 'rahima@example.org',
                    properties: { district: 'gaibandha', team: '7' },
                    roles: [
                        {
                            role: 'supervisor',
                            rows: { kind: 'match', field: 'location/district', property: 'district' },
                            expires_at: Date.UTC(2027, 11, 31, 18),
                        },
                        { role: 'data-manager', rows: all },
                    ],
                },
                project.id,
            );
            await owner.person(
                {
                    name: 'Mst. Shahnaz Parvin Chowdhury',
                    email: 'shahnaz@example.org',
                    roles: [{ role: own.id, rows: all }],
                },
                project.id,
            );
            await owner.person({
                name: 'Kamal Uddin',
                email: 'kamal@example.org',
                roles: [{ role: 'auditor', rows: all }],
            });
            const gone = await owner.person(
                { name: 'Sohel Rana', roles: [{ role: 'collector', rows: all }] },
                project.id,
            );
            await owner.put('PUT /api/v1/people/{person}', {
                path: { person: gone.id },
                body: { name: gone.name, email: '', language: 'bn', status: 'disabled', properties: {} },
            });
            const collector = await owner.colleague(
                { name: 'Mizan Rahman', roles: [{ role: 'collector', rows: all }] },
                project.id,
            );
            const guarded = await owner.colleague({ name: 'Nasrin Akter' });
            const { secret } = await guarded.call('POST /api/v1/me/second-step');
            await guarded.call('POST /api/v1/me/second-step/confirm', { body: { code: totp(secret) } });
            const renewing = await owner.colleague({ name: 'Farida Yasmin' });
            const link = await owner.call('POST /api/v1/people/{person}/link', {
                path: { person: rahima.id },
                body: {},
            });

            const [bare, young, strict, saved] = await Promise.all([
                Server.start(),
                Server.start(),
                Server.start(),
                Server.start(),
            ]);
            await Promise.all([young.setUp(), strict.setUp(), saved.setUp()]);
            const first = await Someone.enter(young, OWNER.email, OWNER.password);
            const asked = await Someone.enter(strict, OWNER.email, OWNER.password);
            const settings = await asked.call('GET /api/v1/settings');
            await asked.put('PUT /api/v1/settings', { body: { ...settings, second_step: 'everyone' } });
            const keeper = await Someone.enter(saved, OWNER.email, OWNER.password);
            const { since } = await keeper.call('POST /api/v1/backups/code');
            await keeper.call('POST /api/v1/backups/code/kept', { body: { since } });
            await expect.poll(async () => (await keeper.call('GET /api/v1/backups')).items.length).toBe(1);
            await use({
                site,
                owner,
                collector,
                guarded,
                secret,
                renewing,
                project: project.id,
                empty: empty.id,
                jahid: jahid.id,
                rahima: rahima.id,
                role: own.id,
                link: link.url,
                bare,
                young,
                first,
                strict,
                asked,
                saved,
                keeper,
            });
            await Promise.all([bare.stop(), young.stop(), strict.stop(), saved.stop()]);
        },
        { scope: 'worker' },
    ],
});

interface Scene {
    /** Who looks at it; the owner if nobody is named. */
    who?: (t: Town, look: Look) => Someone | null;
    on?: (t: Town) => Server;
    at: string | ((t: Town) => string);
    /** What happens on the page before the picture is taken. */
    act?: (page: Page, say: (key: string) => string, t: Town) => Promise<void>;
    /** Rules of axe that do not fit here, with the reason beside it. */
    without?: string[];
}

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first();

/** Waits for `next`. On a slow computer the pictures before took so long that the server asks for the password. */
async function confirmed(page: Page, next: Locator): Promise<void> {
    const asked = page.locator('dialog input[type=password]');
    await next.or(asked).first().waitFor();
    if (await asked.isVisible()) {
        await asked.fill(PASSWORD);
        await asked.press('Enter');
        await next.waitFor();
    }
}
const stranger = () => null;
const inProject = (path: string) => (t: Town) => `/projects/${t.project}/${path}`;

const SCENES: Record<string, Scene> = {
    setup: { who: stranger, on: (t) => t.bare, at: '/' },
    'setup-errors': {
        who: stranger,
        on: (t) => t.bare,
        at: '/',
        act: (page, say) => button(page, say('setup_do')).click(),
    },
    'sign-in': { who: stranger, at: '/' },
    'sign-in-refused': {
        who: stranger,
        at: '/sign-in',
        act: async (page, say) => {
            await page.locator('form input').first().fill('nobody@example.org');
            await page.locator('form input').nth(1).fill('something wrong');
            await button(page, say('sign_in')).click();
            await page.locator('.ui-banner').waitFor();
        },
    },
    'sign-in-code': {
        who: stranger,
        at: '/sign-in',
        act: async (page, say, t) => {
            await page.locator('form input').first().fill(t.guarded.email);
            await page.locator('form input').nth(1).fill(PASSWORD);
            await button(page, say('sign_in')).click();
            await page.getByLabel(say('code'), { exact: true }).waitFor();
        },
    },
    welcome: { who: stranger, at: (t) => t.link },
    'welcome-spent': { who: stranger, at: '/welcome#used-before' },
    'second-step-forced': { who: (t) => t.asked, on: (t) => t.strict, at: '/' },
    overview: { at: '/' },
    'overview-new-site': { who: (t) => t.first, on: (t) => t.young, at: '/' },
    'overview-collector': { who: (t) => t.collector, at: '/' },
    projects: { at: '/projects' },
    'projects-new': { at: '/projects?new' },
    'projects-none': { who: (t) => t.first, on: (t) => t.young, at: '/projects' },
    'project-settings': { at: inProject('settings') },
    'project-archive': {
        at: inProject('settings'),
        act: (page, say) => button(page, say('archive')).click(),
    },
    'project-collector': { who: (t) => t.collector, at: (t) => `/projects/${t.project}` },
    team: { at: inProject('team') },
    'team-empty': { at: (t) => `/projects/${t.empty}/team` },
    'team-new': { at: inProject('team/new') },
    'team-new-errors': {
        at: inProject('team/new'),
        act: async (page, say) => {
            await page.locator('select').last().selectOption('supervisor');
            await page.getByRole('radio', { name: say('rows_match') }).check();
            await button(page, say('add_do')).click();
        },
    },
    'team-person': { at: (t) => `/projects/${t.project}/team/${t.rahima}` },
    'team-role': {
        at: (t) => `/projects/${t.project}/team/${t.jahid}`,
        act: (page, say) => button(page, say('role_more')).click(),
    },
    'device-code': {
        at: (t) => `/projects/${t.project}/team/${t.jahid}?added`,
        act: async (page, say) => {
            await button(page, say('device_connect')).click();
            await page.locator('.ui-qr').waitFor();
        },
    },
    'password-link': {
        at: (t) => `/projects/${t.project}/team/${t.rahima}`,
        act: async (page, say) => {
            await button(page, say('link_make')).click();
            await page.locator('dialog code').waitFor();
        },
    },
    people: { at: '/people' },
    'person-new': { at: '/people/new' },
    person: { at: (t) => `/people/${t.rahima}` },
    'person-myself': { at: (t) => `/people/${t.owner.me.id}` },
    roles: { at: '/people/roles' },
    'role-ready-made': { at: '/people/roles/supervisor' },
    'role-own': { at: (t) => `/people/roles/${t.role}` },
    'role-new': { at: '/people/roles/new' },
    settings: { at: '/settings' },
    audit: { at: '/audit' },
    'audit-entry': {
        at: '/audit?action=role.given',
        act: (page) => page.locator('.ui-table').getByRole('button').last().click(),
    },
    'audit-checked': {
        at: '/audit',
        act: async (page, say) => {
            await button(page, say('check')).click();
            await page.locator('.ui-banner').waitFor();
        },
    },
    server: { who: (t) => t.keeper, on: (t) => t.saved, at: '/server' },
    'server-new': { at: '/server' },
    backups: { who: (t) => t.keeper, on: (t) => t.saved, at: '/server/backups' },
    'backup-delete': {
        who: (t) => t.keeper,
        on: (t) => t.saved,
        at: '/server/backups',
        act: (page) => page.locator('.ui-list').getByRole('button').last().click(),
    },
    'backup-code': { at: '/server/backups/code' },
    'backup-code-made': {
        at: '/server/backups/code',
        act: async (page, say) => {
            await button(page, say('code_make')).click();
            await confirmed(page, page.locator('.ui-code'));
            await button(page, say('code_use')).click();
        },
    },
    'backup-key': {
        at: '/server/backups/code',
        act: async (page, say) => {
            await page.getByRole('radio', { name: say('with_key') }).check();
            await button(page, say('key_use')).click();
        },
    },
    licences: {
        at: '/server/licences',
        act: (page) => page.locator('.c-licences summary').first().click(),
    },
    account: { at: '/account' },
    'account-second-step': { at: '/account/second-step' },
    'account-second-step-on': { who: (t) => t.guarded, at: '/account/second-step' },
    'recovery-codes': {
        // The server lets nobody try more than five codes and passwords in a row, so the last looks are somebody else.
        who: (t, look) => (look.size === 'phone' ? t.collector : t.renewing),
        at: '/account/second-step',
        act: async (page, say) => {
            // From the second look on it is there already and is renewed.
            const again = button(page, say('continue'));
            const code = page.locator('.c-steps code');
            await code.or(again).waitFor();
            if (await again.isVisible()) await again.click();
            await confirmed(page, code);
            const secret = (await code.innerText()).replace(/\s/g, '');
            await page.locator('.c-steps input').fill(totp(secret));
            await button(page, say('second_step_switch_on')).click();
            await page.locator('.c-codes').waitFor();
        },
    },
    menu: {
        // An open menu stands outside the landmarks, as a dialog does, and has the focus.
        without: ['region'],
        at: '/projects',
        act: async (page, say) => {
            const menu = button(page, say('menu'));
            await ((await menu.isVisible()) ? menu : button(page, say('account_menu'))).click();
        },
    },
    'confirm-password': {
        at: '/people/roles/new?from=supervisor',
        act: async (page, say) => {
            await askForPassword(page, '**/api/v1/roles');
            await button(page, say('save')).click();
            await page.locator('dialog input[type=password]').waitFor();
        },
    },
    'no-connection': {
        at: '/projects',
        act: async (page, say) => {
            await page.context().setOffline(true);
            await page.locator('.ui-sidenav a, .ui-bottomnav a').filter({ visible: true }).first().click();
            await page.getByText(say('lost')).waitFor();
        },
    },
    'not-found': { at: '/nowhere' },
    'not-allowed': { who: (t) => t.collector, at: '/people' },
};

for (const [name, scene] of Object.entries(SCENES)) {
    it(name, async ({ town, open }) => {
        it.setTimeout(240_000);
        for (const look of LOOKS) {
            const say = words(look.language ?? 'en', 'server', 'common', 'people', 'console');
            const who = scene.who ? scene.who(town, look) : town.owner;
            const on = scene.on?.(town) ?? town.site;
            const at = typeof scene.at === 'string' ? scene.at : scene.at(town);
            const page = await open(who, at, look, on);
            await page.waitForLoadState('networkidle');
            await scene.act?.(page, say, town);
            await page.waitForTimeout(200);
            await inspect(page, name, look, scene.without);
            await page.context().close();
        }
    });
}
