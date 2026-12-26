// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { makeKey } from './forms-keys';
import { type Ask, collect, Desk, excel, picture, wells, WELLS, workbook } from './forms-kit';
import { inspect, LOOKS, words } from './looks';
import { OWNER, Someone, test } from './site';

// Every page of the Forms area in several sizes, languages and colours; see looks.ts.

interface Town {
    owner: Someone;
    /** Prepares forms but does not publish them, and does not see the team or the shared lists. */
    designer: Someone;
    desk: Desk;
    empty: string;
    /** By their form ID. */
    forms: Record<'wells' | 'pumps' | 'rice' | 'health' | 'visit', string>;
    first: string;
    draft: string;
    key: Buffer;
}

const PUMPS: readonly Ask[] = [
    { name: 'pump', label: 'Which pump is it?', bangla: 'কোন পাম্প?', image: 'pump.png' },
    { name: 'mechanic', label: 'Who repaired it?', bangla: 'কে মেরামত করেছেন?', from: 'mechanics.csv' },
    { name: 'cost', type: 'int', label: 'What did it cost, in taka?', bangla: 'কত টাকা লেগেছে?' },
    {
        name: 'sound',
        label: 'Listen to the pump. Is it loud?',
        bangla: 'পাম্পের শব্দ কি জোরে?',
        image: 'loud.png',
    },
];

/** The next version of the form about tube wells, with changes of every level. */
const NEXT: readonly Ask[] = [
    { name: 'owner', label: 'Who looks after the tube well?', bangla: 'নলকূপটি কে দেখেন?' },
    { name: 'depth', type: 'date', label: 'When was it dug?', bangla: 'কবে বসানো হয়েছে?' },
    { ...WELLS[2]!, choices: WELLS[2]!.choices!.slice(0, 2) },
    { name: 'arsenic', label: 'Has the water been tested for arsenic?', bangla: 'আর্সেনিক পরীক্ষা হয়েছে?' },
    { name: 'platform', label: 'Is there a concrete platform?', bangla: 'পাকা পাটাতন আছে?' },
    { name: 'photo_ok', label: 'May we take a photo?', bangla: 'ছবি তুলতে পারি?' },
    {
        name: 'distance',
        type: 'int',
        label: 'How far is the nearest latrine?',
        bangla: 'কাছের পায়খানা কত দূরে?',
    },
    { name: 'remarks', label: 'Remarks', bangla: 'মন্তব্য' },
];

const it = test.extend<object, { town: Town }>({
    town: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const desk = await Desk.open(owner, 'Water in Gaibandha');
            const { project } = desk;
            const empty = await owner.project('Boat clinic visits');
            const lists = 'POST /api/v1/projects/{project}/lists';
            await owner.call(lists, {
                path: { project },
                body: {
                    name: 'mechanics',
                    title: 'Pump mechanics',
                    properties: ['union'],
                    settings: {
                        access: 'all',
                        property: '',
                        person_property: '',
                        approval: false,
                        conflicts: 'newest',
                    },
                },
            });

            const made = await desk.form('tube-wells', {
                source: excel(wells()),
                notes: 'First version, for the survey in January',
            });
            await collect(desk, made, 14);
            await desk.next(made.id, 'tube-wells', {
                version: '2',
                source: excel(wells()),
                notes: 'Bangla wording corrected after the training in Fulchhari',
            });
            await desk.publish(made.id);
            await desk.next(made.id, 'tube-wells', { version: '3', asks: NEXT, source: excel(wells()) });
            const pumps = await desk.draft('pump-repairs', {
                name: 'Pump repairs',
                asks: PUMPS,
                source: excel(wells()),
                files: { 'pump.png': picture },
                warnings: [
                    {
                        severity: 'warning',
                        code: 'image_size_not_limited',
                        args: {},
                        at: { sheet: 'survey', row: 9, column: 'parameters', cell: 'H9' },
                    },
                    { renumbered: '1' },
                ].map((x) => JSON.stringify(x)),
            });
            const rice = await desk.form('rice-prices', { name: 'Rice prices in the weekly market' });
            const status = (form: typeof rice, to: string) =>
                owner.call('PUT /api/v1/forms/{form}', {
                    path: { form: form.id },
                    body: { name: form.name, status: to, access: form.access, settings: form.settings },
                });
            await status(rice, 'closing');
            await status(await desk.form('flood-2025', { name: 'Flood damage 2025' }), 'closed');
            const visit = await desk.form('household', { name: 'Household visit' });
            const people = ['Jahid Hasan', 'Mizan Rahman', 'Ruma Akter'];
            const team = [];
            for (const name of people)
                team.push(
                    await owner.person(
                        { name, roles: [{ role: 'collector', rows: { kind: 'all' } }] },
                        project,
                    ),
                );
            await owner.call('PUT /api/v1/forms/{form}/people', {
                path: { form: visit.id },
                body: { people: [team[0]!.id, team[2]!.id] },
            });
            await owner.call('PUT /api/v1/forms/{form}', {
                path: { form: visit.id },
                body: {
                    name: visit.name,
                    status: visit.status,
                    access: 'listed',
                    settings: visit.settings,
                },
            });
            const health = await desk.form('mothers-health', { name: 'Health of mothers' });
            const keys = [await makeKey(), await makeKey()];
            await owner.call('PUT /api/v1/forms/{form}/encryption', {
                path: { form: health.id },
                body: {
                    mode: 'e2ee',
                    recipients: keys.map((k) => k.recipient),
                    holders: ['Selina Parvin', 'Rahima Khatun'],
                },
            });
            const designer = await owner.colleague(
                { name: 'Nasrin Akter', roles: [{ role: 'form-designer', rows: { kind: 'all' } }] },
                project,
            );
            const { draft } = await owner.call('GET /api/v1/forms/{form}/draft', { path: { form: made.id } });
            const versions = await owner.call('GET /api/v1/forms/{form}/versions', {
                path: { form: made.id },
            });
            await use({
                owner,
                designer,
                desk,
                empty: empty.id,
                forms: { wells: made.id, pumps: pumps.id, rice: rice.id, health: health.id, visit: visit.id },
                first: versions.find((v) => v.version === '1')!.id,
                draft: draft.version.id,
                key: Buffer.from(`# A key\n${keys[0]!.secret}\n`),
            });
        },
        { scope: 'worker' },
    ],
});

interface Scene {
    who?: 'designer';
    at: string | ((t: Town) => string);
    /** What happens on the page before the picture is taken. */
    act?: (page: Page, say: (key: string) => string, t: Town) => Promise<void>;
    /** Rules of axe that do not fit here, with the reason beside it. */
    without?: string[];
}

const inForms = (path: string) => (t: Town) => `/projects/${t.desk.project}/forms${path}`;
const form =
    (id: keyof Town['forms'], path = '') =>
    (t: Town) =>
        inForms(`/${t.forms[id]}${path}`)(t);
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first();
const files = (page: Page) => page.locator('main input[type=file]').first();
const opened = (page: Page) =>
    page.locator('.try-screen .fill-label, .guide-try .fill-label').first().waitFor();

const SCENES: Record<string, Scene> = {
    forms: { at: inForms('') },
    'forms-empty': { at: (t) => `/projects/${t.empty}/forms` },
    'form-new': { at: inForms('/new') },
    'form-new-mistakes': {
        at: inForms('/new'),
        act: async (page) => {
            const sheets = wells();
            sheets.survey[2]![0] = 'integr';
            sheets.survey.push(['select_one sources', 'source', 'Where from?', 'কোথা থেকে?', '']);
            sheets.survey.push(['text', 'owner', 'Who else?', 'আর কে?', '']);
            await files(page).setInputFiles(workbook(sheets));
            await page.locator('section[role=alert]').waitFor({ timeout: 60_000 });
        },
    },
    'form-new-taken': {
        at: inForms('/new'),
        act: async (page) => {
            await files(page).setInputFiles(workbook(wells()));
            await page.locator('.ui-banner-error').waitFor({ timeout: 60_000 });
        },
    },
    form: { at: form('wells') },
    'form-published': { at: form('visit', '?published') },
    'form-draft': { at: form('pumps') },
    'form-stopped': { at: form('rice') },
    'form-close': { at: form('rice'), act: (page, say) => button(page, say('move_closed')).click() },
    'draft-changes': { at: form('wells', '/draft') },
    'draft-files': { at: form('pumps', '/draft') },
    'draft-list': {
        at: form('pumps', '/draft'),
        act: async (page, say) => {
            const row = page.getByRole('listitem').filter({ hasText: 'mechanics.csv' });
            await row.getByRole('button').last().click();
            await page.getByRole('menuitem', { name: say('file_from_list') }).click();
            await page.getByRole('dialog').waitFor();
        },
    },
    'draft-designer': { who: 'designer', at: form('pumps', '/draft') },
    'draft-next': { at: form('rice', '/draft') },
    try: { at: (t) => form('wells', `/versions/${t.first}/try`)(t), act: opened },
    'try-wide': {
        who: 'designer',
        at: (t) => form('wells', `/versions/${t.draft}/try`)(t),
        act: async (page, say) => {
            await opened(page);
            // Not offered on a phone, where the form is as wide as the page in any case.
            const wide = page.getByRole('radio', { name: say('try_wide') });
            if (await wide.count()) await wide.check();
        },
    },
    version: { at: (t) => form('wells', `/versions/${t.first}`)(t) },
    'form-people': { at: form('wells', '/people') },
    'form-people-chosen': { at: form('visit', '/people') },
    'form-settings': { at: form('wells', '/settings') },
    'form-delete': {
        at: form('wells', '/settings'),
        act: (page, say) => button(page, say('delete')).click(),
    },
    encryption: { at: form('visit', '/encryption') },
    'encryption-on': { at: form('health', '/encryption') },
    'encryption-key': {
        at: form('visit', '/encryption'),
        act: async (page, say) => {
            await button(page, say('make')).click();
            await button(page, say('make')).click();
            await page.locator('.c-steps').first().waitFor();
        },
    },
    'encryption-known': {
        at: form('visit', '/encryption'),
        act: (page, say) => button(page, say('holder_known')).click(),
    },
    keys: { at: '/keys' },
    'keys-checked': {
        at: '/keys',
        act: async (page, _, t) => {
            await files(page).setInputFiles({ name: 'key.txt', mimeType: 'text/plain', buffer: t.key });
            await page.locator('.ui-banner-success').waitFor();
        },
    },
    guide: { at: inForms('/guide') },
    'guide-example': {
        at: inForms('/guide'),
        act: async (page) => {
            await page.locator('.guide-types button').nth(5).click();
            await opened(page);
        },
    },
};

for (const [name, scene] of Object.entries(SCENES)) {
    it(name, async ({ town, open }) => {
        it.setTimeout(180_000);
        for (const look of LOOKS) {
            const say = words(look.language ?? 'en', 'common', 'console', 'keys', 'forms');
            const at = typeof scene.at === 'string' ? scene.at : scene.at(town);
            const page = await open(scene.who ? town.designer : town.owner, at, look);
            await page.waitForLoadState('networkidle');
            await scene.act?.(page, say, town);
            await page.waitForTimeout(200);
            await inspect(page, name, look, scene.without);
            await page.context().close();
        }
    });
}
