// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { type Fieldwork, fieldwork, keyFile, sealedForm, twins } from './fieldwork';
import { inspect, LOOKS, words } from './looks';
import { publish, visitForm } from './phone';
import { OWNER, Someone, test } from './site';

// Every page about the records of a form in several sizes, languages and colours; see looks.ts.

interface Town extends Fieldwork {
    owner: Someone;
    /** Sees totals, but no single record. */
    viewer: Someone;
    project: string;
    /** A project without forms, and a form that nobody has filled in. */
    empty: string;
    unused: string;
    sealed: { form: string; key: string };
    pair: { form: string; aside: string };
}

test.use({ actionTimeout: 15_000 });
const it = test.extend<object, { town: Town }>({
    town: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const { id: project } = await owner.project('Household survey 2027');
            const work = await fieldwork(owner, project, { count: 48 });
            const sealed = await sealedForm(owner, project, 16);
            const unused = await publish(
                owner,
                project,
                'Rice prices',
                visitForm
                    .replaceAll('household-visit', 'rice-prices')
                    .replace('<h:title>Household visit', '<h:title>Rice prices'),
            );
            const viewer = await owner.colleague(
                { name: 'Nasima Akter', roles: [{ role: 'viewer', rows: { kind: 'all' } }] },
                project,
            );
            const pair = await twins(owner, project);
            const { id: empty } = await owner.project('Boat clinic visits');
            await use({ ...work, owner, viewer, project, empty, unused, sealed, pair });
        },
        { scope: 'worker', timeout: 120_000 },
    ],
});

type Say = (key: string) => string;
interface Scene {
    who?: (t: Town) => Someone;
    at: (t: Town) => string;
    act?: (page: Page, say: Say, t: Town) => Promise<void>;
    /** Rules of axe that do not fit here, with the reason beside it. */
    without?: string[];
}

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first();
const about =
    (path = '') =>
    (t: Town) =>
        `/projects/${t.project}/data/${t.form}${path}`;
const record =
    (which: (r: Fieldwork['records']) => string, path = '') =>
    (t: Town) =>
        about(`/${which(t.records)}${path}`)(t);
/** In the rows of a table, which are blocks below one another on a phone. */
const inRow = (page: Page, what: string) => page.locator(`tbody ${what}, .ui-table-block ${what}`);
const tick = (page: Page, n: number) => inRow(page, 'input[type=checkbox]').nth(n).check();
const opened = (page: Page) => page.locator('dialog[open]').waitFor();
const bring =
    (then?: (page: Page, say: Say) => Promise<unknown>) => async (page: Page, say: Say, t: Town) => {
        await button(page, say('key_do')).click();
        await page.locator('dialog input[type=file]').setInputFiles(keyFile(t.sealed.key));
        await button(page, say('key_close')).waitFor();
        await then?.(page, say);
        await page.waitForLoadState('networkidle');
    };
const sealed =
    (path = '') =>
    (t: Town) =>
        `/projects/${t.project}/data/${t.sealed.form}${path}`;

const SCENES: Record<string, Scene> = {
    'data-forms': { at: (t) => `/projects/${t.project}/data` },
    'data-forms-none': { at: (t) => `/projects/${t.empty}/data` },
    'data-records': { at: about() },
    'data-records-none': { at: (t) => `/projects/${t.project}/data/${t.unused}` },
    'data-records-filtered': { at: about('?q=karim&where=place/district~in~gaibandha') },
    'data-records-none-fit': { at: about('?q=nobody') },
    'data-records-chosen': {
        at: about(),
        act: async (page) => {
            await tick(page, 0);
            await tick(page, 1);
        },
    },
    'data-review-many': {
        at: about(),
        act: async (page, say) => {
            await tick(page, 0);
            await tick(page, 1);
            await button(page, say('send_back')).click();
            await opened(page);
        },
    },
    'data-columns': {
        at: about(),
        act: async (page, say) => {
            await button(page, say('columns')).click();
            await opened(page);
        },
    },
    'data-filter': {
        at: about(),
        act: async (page, say) => {
            await button(page, say('filter_add')).click();
            await opened(page);
            await page.getByRole('combobox', { name: say('filter_field') }).focus();
            for (let i = 0; i < 9; i++) await page.keyboard.press('ArrowDown');
            await page.keyboard.press('Enter');
        },
    },
    'data-record': { at: record((r) => r.corrected) },
    'data-record-sent-back': { at: record((r) => r.sentBack) },
    'data-record-conflict': { at: record((r) => r.conflict) },
    'data-record-aside': { at: record((r) => r.aside) },
    'data-record-bin': { at: record((r) => r.binned) },
    'data-record-picture': {
        at: record((r) => r.corrected),
        act: async (page) => {
            await page.locator('.d-picture').first().click();
            await opened(page);
        },
    },
    'data-send-back': {
        at: record((r) => r.plain[0]!),
        act: async (page, say) => {
            await button(page, say('send_back')).click();
            await opened(page);
            await page.locator('dialog[open] button[type=submit]').click();
        },
    },
    'data-correct': { at: record((r) => r.plain[1]!, '/correct') },
    'data-compare': { at: record((r) => r.conflict, '/compare') },
    'data-twin': { at: (t) => `/projects/${t.project}/data/${t.pair.form}/${t.pair.aside}/twin` },
    'data-aside': { at: about('/aside') },
    'data-bin': { at: about('/bin') },
    'data-purge': {
        at: about('/bin'),
        act: async (page, say) => {
            await tick(page, 0);
            await button(page, say('purge')).click();
            await page.locator('dialog[open]').waitFor();
        },
    },
    'data-charts': { at: about('/charts') },
    'data-charts-compared': { at: about('/charts?by=place/district') },
    'data-charts-totals': { who: (t) => t.viewer, at: about('/charts') },
    'data-map': { at: about('/map') },
    'data-map-coloured': { at: about('/map?colour=place/district') },
    'data-checks': { at: about('/checks') },
    'data-export': { at: about('/export') },
    'data-export-some': {
        at: about('/export'),
        act: async (page, say) => {
            await page.getByRole('radio', { name: say('export_some') }).check();
            await button(page, say('export_kinds_more')).click();
            await page.getByRole('radio', { name: 'CSV' }).check();
        },
    },
    'data-sealed': { at: sealed() },
    'data-sealed-record': {
        at: sealed(),
        act: async (page) => {
            await inRow(page, 'a').first().click();
            await page.getByRole('region').first().waitFor();
            await page.waitForLoadState('networkidle');
        },
    },
    'data-sealed-charts': { at: sealed('/charts') },
    'data-sealed-export': { at: sealed('/export') },
    'data-key': {
        at: sealed(),
        act: async (page, say) => {
            await button(page, say('key_do')).click();
            await opened(page);
        },
    },
    'data-opened': { at: sealed(), act: bring() },
    'data-opened-record': {
        at: sealed(),
        act: bring((page) => inRow(page, 'a').last().click()),
    },
    'data-opened-charts': { at: sealed('/charts'), act: bring() },
    'data-opened-map': { at: sealed('/map'), act: bring() },
    'data-opened-export': { at: sealed('/export'), act: bring() },
};

for (const [name, scene] of Object.entries(SCENES)) {
    it(name, async ({ town, open }) => {
        it.setTimeout(180_000);
        for (const look of LOOKS) {
            const say = words(look.language ?? 'en', 'common', 'console', 'keys', 'data');
            const page = await open(scene.who?.(town) ?? town.owner, scene.at(town), look);
            await page.waitForLoadState('networkidle');
            await scene.act?.(page, say, town);
            await page.waitForTimeout(300);
            await inspect(page, name, look, scene.without);
            await page.context().close();
        }
    });
}
