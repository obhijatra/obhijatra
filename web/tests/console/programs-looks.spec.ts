// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { collect, Desk } from './forms-kit';
import { allow, Listener } from './listener';
import { inspect, LOOKS, words } from './looks';
import { expect, OWNER, Someone, test } from './site';

// Every page for other apps and programs in several sizes, languages and colours; see looks.ts.

interface Town {
    owner: Someone;
    /** A project with phones, keys and webhooks, and one without. */
    busy: string;
    empty: string;
    hook: string;
    person: string;
}

const it = test.extend<object, { town: Town }>({
    town: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const other = await Listener.start();
            await allow(owner, { survey_apps: true, hook_hosts: ['localhost', '192.168.1.0/24'] });
            const desk = await Desk.open(owner, 'Water in Gaibandha');
            const { project } = desk;
            const form = await desk.form('tube-wells', { name: 'Tube wells' });
            const phones = ['Old Samsung of the union office', 'Second phone', 'Borrowed phone'];
            for (const [i, name] of ['Rahima Khatun', 'Karim Uddin', 'Jahanara Begum'].entries()) {
                const roles = [{ role: 'collector', rows: { kind: 'all' } }];
                const { id } = await owner.person({ name, roles }, project);
                const { survey_app: app } = await owner.call('POST /api/v1/projects/{project}/survey-apps', {
                    path: { project },
                    body: { person: id, name: phones[i]!, expires_at: 0 },
                });
                if (i === 2) await owner.call('DELETE /api/v1/survey-apps/{app}', { path: { app: app.id } });
            }
            const year = Date.now() + 360 * 86_400_000;
            for (const [name, where] of [
                ['Nightly export', project],
                ['Household list from the head office', ''],
            ] as const)
                await owner.call('POST /api/v1/keys', {
                    body: {
                        name,
                        project: where,
                        capabilities: ['form.read', 'project.read', 'submission.export', 'submission.read'],
                        expires_at: year,
                    },
                });
            const hook = (name: string, url: string) =>
                owner.call('POST /api/v1/projects/{project}/hooks', {
                    path: { project },
                    body: {
                        name,
                        url,
                        form: form.id,
                        events: ['record.received', 'record.reviewed'],
                        answers: 'chosen',
                        fields: ['depth'],
                        headers: [{ name: 'X-Office', value: 'gaibandha' }],
                    },
                });
            const { hook: main } = await hook('Dashboard of the head office', other.url);
            const paused = await hook('Map of the union', 'https://maps.example.org/obhijatra/records');
            await owner.call('POST /api/v1/hooks/{hook}/pause', { path: { hook: paused.hook.id } });
            await owner.call('POST /api/v1/hooks/{hook}/test', { path: { hook: main.id } });
            await collect(desk, form, 2);
            await expect.poll(() => other.said.length, { timeout: 15_000 }).toBe(3);
            other.status = 503;
            other.text = '{"error":"The dashboard is closed for maintenance until nine."}';
            await collect(desk, form, 1, 'Shefali Rani');
            await expect.poll(() => other.said.length, { timeout: 15_000 }).toBe(4);
            const empty = await owner.project('Fishing nets');
            await use({
                owner,
                busy: `/projects/${project}`,
                empty: `/projects/${empty.id}`,
                hook: main.id,
                person: owner.me.id,
            });
            await other.stop();
        },
        { scope: 'worker' },
    ],
});

type Say = (key: string) => string;
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true });

const SCENES: Record<string, { at: (t: Town) => string; act?: (page: Page, say: Say) => Promise<void> }> = {
    'programs-settings': { at: () => '/settings' },
    apps: { at: (t) => `${t.busy}/devices/apps` },
    'apps-none': { at: (t) => `${t.empty}/devices/apps` },
    'apps-new': {
        at: (t) => `${t.busy}/devices/apps/new`,
        act: async (page, say) => {
            await button(page, say('app_make')).click();
            await page.locator('[aria-invalid=true]').first().waitFor();
        },
    },
    'apps-made': {
        at: (t) => `${t.busy}/devices/apps/new`,
        act: async (page, say) => {
            const person = page.getByRole('combobox', { name: say('app_person') });
            // Whoever types there sees the box. WebKit types into one below the edge of the window as well.
            await person.scrollIntoViewIfNeeded();
            await person.fill('Karim');
            await page.getByRole('option').first().click();
            await field(page, say('app_name')).fill('Third phone');
            await button(page, say('app_make')).click();
            await page.getByRole('img', { name: say('app_qr') }).waitFor();
        },
    },
    keys: { at: () => '/account' },
    'keys-person': { at: (t) => `/people/${t.person}` },
    'key-new': {
        at: () => '/account/keys/new',
        act: async (page, say) => {
            await button(page, say('key_new')).click();
            await page.locator('[aria-invalid=true]').first().waitFor();
        },
    },
    'key-made': {
        at: () => '/account/keys/new',
        act: async (page, say) => {
            await field(page, say('key_name')).fill('Nightly export');
            await page.getByRole('checkbox').nth(2).check();
            await button(page, say('key_new')).click();
            await page.locator('code').first().waitFor();
        },
    },
    hooks: { at: (t) => `${t.busy}/hooks` },
    'hooks-none': { at: (t) => `${t.empty}/hooks` },
    'hook-new': {
        at: (t) => `${t.busy}/hooks/new`,
        act: async (page, say) => {
            await button(page, say('hook_header_add')).click();
            await button(page, say('hook_make')).click();
            await page.locator('[aria-invalid=true]').first().waitFor();
        },
    },
    'hook-made': {
        at: (t) => `${t.empty}/hooks/new`,
        act: async (page, say) => {
            await field(page, say('hook_name')).fill('Dashboard');
            await field(page, say('hook_address')).fill('https://192.168.1.20/records');
            await button(page, say('hook_make')).click();
            await page.locator('code').first().waitFor();
        },
    },
    hook: { at: (t) => `${t.busy}/hooks/${t.hook}` },
    'hook-message': {
        at: (t) => `${t.busy}/hooks/${t.hook}?messages=waiting`,
        act: async (page, say) => {
            await button(page, say('message_details')).first().click();
            await page.getByRole('dialog').waitFor();
        },
    },
    'hook-change': {
        at: (t) => `${t.busy}/hooks/${t.hook}/change`,
        act: (page) => page.getByRole('checkbox').nth(6).waitFor(),
    },
};

for (const [name, scene] of Object.entries(SCENES)) {
    it(name, async ({ town, open }) => {
        it.setTimeout(120_000);
        for (const look of LOOKS) {
            const page = await open(town.owner, scene.at(town), look);
            await page.waitForLoadState('networkidle');
            await scene.act?.(page, words(look.language ?? 'en', 'common', 'console', 'programs'));
            await page.waitForTimeout(200);
            await inspect(page, name, look);
            await page.context().close();
        }
    });
}
