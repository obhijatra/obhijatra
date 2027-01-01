// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Every page of the app in several sizes, languages and colours: no barrier that axe can find,
// nothing to scroll sideways, and a picture for people to look at. The pictures are in
// test-results/pictures/collect or the folder E2E_PICTURES names; letters are drawn a little
// differently on every system, so they are not compared by machine.
import { mkdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import AxeBuilder from '@axe-core/playwright';
import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import type { Locator, Page } from '@playwright/test';
import { conformanceForm } from '../e2e/office';
import { type Look, PIN, SIZES, expect, test } from './app';
import { visitForm } from './forms';

const folder =
    process.env.E2E_PICTURES ??
    fileURLToPath(new URL('../../test-results/pictures/collect', import.meta.url));
mkdirSync(folder, { recursive: true });

const LOOKS: Required<Look>[] = [
    { size: 'phone', scheme: 'light', language: 'en', text: 100 },
    { size: 'phone', scheme: 'dark', language: 'bn', text: 100 },
    { size: 'phone', scheme: 'light', language: 'bn', text: 200 },
    { size: 'tablet', scheme: 'light-hc', language: 'bn', text: 100 },
    { size: 'tablet', scheme: 'dark', language: 'en', text: 100 },
    { size: 'desktop', scheme: 'light', language: 'en', text: 100 },
    { size: 'desktop', scheme: 'dark-hc', language: 'bn', text: 100 },
];

const words = (language: string) =>
    Object.assign(
        {},
        ...['common', 'fill', 'collect'].map((area) =>
            JSON.parse(
                readFileSync(new URL(`../../../strings/${area}.${language}.json`, import.meta.url), 'utf8'),
            ),
        ),
    ) as Record<string, string>;

const sideways = (page: Page) =>
    page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

for (const look of LOOKS) {
    const title = `${look.size} ${look.scheme} ${look.language}${look.text > 100 ? ` ${look.text}` : ''}`;
    const wording = words(look.language);

    test(title, async ({ office, phone, browserName }) => {
        test.skip(browserName !== 'chromium', 'one browser is enough to look at');
        test.setTimeout(600_000);
        const say = (key: string) => {
            if (!wording[key]) throw new Error(`No wording for ${key}`);
            return wording[key];
        };
        const rina = await office.collector(look.language === 'bn' ? 'রিনা দাস' : 'Rina Das');
        const her = phone(look);
        let page = await her.open();
        const button = (key: string, within: Page | Locator = page) =>
            within.getByRole('button', { name: say(key), exact: true }).first();
        /** Follows a link inside the app, by its address. */
        const to = async (path: string) => {
            await page.locator(`a[href="/collect${path}"]`).filter({ visible: true }).first().click();
            await page.locator('h1').waitFor();
        };
        const pin = (text = PIN) => page.locator('input[type=password]').first().fill(text);
        /** Chooses a PIN: the same twice. */
        const choose = async (text = PIN) => {
            await pin(text);
            await page.locator('input[type=password]').nth(1).fill(text);
            await button('pin_save').click();
        };

        async function shot(name: string, without: string[] = []): Promise<void> {
            await page.locator('h1').first().waitFor();
            await page.waitForTimeout(250);
            const where = `${name}, ${title}`;
            expect.soft(await sideways(page), where).toBe(0);
            const rules = Object.fromEntries(without.map((id) => [id, { enabled: false }]));
            const { violations } = await new AxeBuilder({ page: page as never })
                .options({ rules: { 'target-size': { enabled: true }, ...rules } })
                .analyze();
            const found = violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join('\n')}`);
            expect.soft(found, where).toEqual([]);
            // As tall as the page, within reason, so that what stays in sight stands at its end.
            const { width, height: usual } = SIZES[look.size];
            const inSight = await page.locator('dialog[open]').count();
            const height = await page.evaluate(() => document.documentElement.scrollHeight);
            const tall = !inSight && height > usual;
            if (tall) await page.setViewportSize({ width, height: Math.min(height, 3200) });
            const file = `${name}-${title.replaceAll(' ', '-')}.png`;
            await page.screenshot({ path: join(folder, file) });
            if (tall) await page.setViewportSize({ width, height: usual });
        }

        await test.step('joining', async () => {
            await shot('join');
            await button('join_scan').click();
            await page.getByRole('dialog').waitFor();
            await shot('join-scan');
            await page.keyboard.press('Escape');
            await to('/join/type');
            await page.getByLabel(say('code'), { exact: true }).fill('K7QD2');
            await button('continue').click();
            await shot('join-type');
            await page.getByLabel(say('server_address'), { exact: true }).fill(office.road.url);
            await page.getByLabel(say('code'), { exact: true }).fill(rina.code);
            await button('continue').click();
            await page.locator('.a-fingerprint').waitFor();
            await shot('join-compare');
            await button('compare_no').click();
            await shot('join-different');
            await page.goto(rina.url);
            await button('join_now').waitFor();
            await shot('join-check');
            await button('join_now').click();
            await page.locator('input[type=password]').first().fill('1234');
            await button('pin_save').click();
            await shot('pin-choose');
            await choose();
        });

        await test.step('nothing there yet', async () => {
            await page.getByText(say('forms_none'), { exact: true }).waitFor();
            await shot('forms-none');
            await to('/drafts');
            await shot('drafts-none');
            await to('/outbox');
            await shot('outbox-none');
            await to('/more');
            await to('/messages');
            await shot('messages-none');
            await to('/more');
        });

        const homes = await test.step('the office begins its work', async () => {
            const trees = await office.list('trees', ['tree_name', 'height']);
            for (const label of ['Old oak', 'Young palm', 'Mango by the well', 'Neem at the school'])
                await office.call(`POST /lists/${trees}/rows`, {
                    label,
                    data: { tree_name: label, height: '7' },
                });
            const file = [{ name: 'trees.csv', list: trees }];
            await office.form('Visit a tree', conformanceForm('entity-change'), file);
            const tall = conformanceForm('entity-change').replace(
                '/root/item"',
                '/root/item[height &gt; 9]"',
            );
            await office.form('Measure a tall tree', tall.replace('id="entity-change"', 'id="tall"'), file);
            const homes = await office.form('Home visit', visitForm);
            const secret = await office.form(
                'Health of mothers',
                visitForm.replace('Home visit', 'Health of mothers').replace('home-visit', 'mothers'),
            );
            const key = await identityToRecipient(await generateHybridIdentity());
            await office.change(secret, '/encryption', { mode: 'e2ee', recipients: [key] });
            for (const [title, body] of [
                ['Welcome to the team', 'Training is on Sunday at nine, in the union hall.'],
                ['Tomorrow', 'The boat leaves at seven.\nBring the rain cover for the phone.'],
            ])
                await office.call(`POST /projects/${office.project}/messages`, {
                    to: 'everyone',
                    role: '',
                    people: [],
                    title,
                    body,
                });
            return homes;
        });
        const press = async (key: string) => await button(key).click();
        /** Puts everything on the server, whatever the language of the app. */
        const sendAll = async () => {
            await page.locator('.a-sync').first().click();
            const sheet = page.getByRole('dialog');
            await expect(async () => {
                await sheet.getByRole('button', { name: say('send_now') }).click();
                await expect(sheet.getByText(say('sync_done'))).toBeVisible({ timeout: 5000 });
            }).toPass();
            await page.keyboard.press('Escape');
        };
        const visit = async (name: string, age: string) => {
            await page.getByRole('link', { name: 'Home visit' }).last().click();
            const answer = page.locator('.fill-page input, .fill input').filter({ visible: true }).first();
            await answer.fill(name);
            await press('next');
            await answer.fill(age);
            await press('next');
            await press('next');
            await press('finalise');
            await page.locator('.a-finished').waitFor();
        };

        await test.step('forms', async () => {
            await sendAll();
            await to('/');
            await page.getByRole('link', { name: 'Home visit' }).waitFor();
            await her.keepsApp();
            await shot('forms');
        });

        await test.step('filling in', async () => {
            office.road.open = false;
            await page.getByRole('link', { name: 'Home visit' }).click();
            await button('next').waitFor();
            await shot('fill');
            await press('save_and_close');
            await visit('Rahima Khatun', '41');
            await shot('fill-finished');
            await press('close');
            await visit('Karim Mia', '33');
            await press('close');
            await page.getByRole('link', { name: 'Home visit' }).click();
            await page.locator('input').filter({ visible: true }).first().fill('Jamuna Rani');
            await press('next');
            await press('save_and_close');
            await page.locator('h1').waitFor();
            await shot('forms-offline');
        });

        await test.step('sending', async () => {
            await to('/outbox');
            await shot('outbox-waiting');
            await page.locator('.a-sync').first().click();
            await page.getByRole('dialog').waitFor();
            await shot('sending');
            await page.keyboard.press('Escape');
            office.road.open = true;
            await sendAll();
            const records = await office.records(homes);
            for (const r of records)
                await office.call(`POST /submissions/${r.id}/review`, {
                    revision: 1,
                    ...(r.title === 'Karim Mia'
                        ? { state: 'approved', note: '' }
                        : { state: 'has_issues', note: 'Is she really 41? Her daughter is 30.' }),
                });
            await sendAll();
            await shot('outbox-sent');
            await to('/');
            await shot('forms-busy');
            await page.getByRole('link', { name: 'Rahima Khatun' }).click();
            await page.getByText('Is she really 41?').waitFor();
            await page
                .locator('main')
                .getByText(/^(41|৪১)$/)
                .waitFor();
            await shot('record');
            await to(`/fill/correct/${page.url().split('/').at(-1)}`);
            await button('request_all').waitFor();
            await shot('fill-correct');
            await press('save_and_close');
        });

        await test.step('drafts', async () => {
            await page.goto('/collect/drafts');
            await pin();
            await press('unlock');
            await page.getByText('Jamuna Rani').waitFor();
            await shot('drafts');
            await page.locator('.ui-list button').first().click();
            await page.locator('dialog[open]').waitFor();
            await shot('draft-delete');
            await page.keyboard.press('Escape');
        });

        await test.step('more', async () => {
            await to('/more');
            await shot('more');
            await to('/messages');
            await shot('messages');
            await page.getByRole('link', { name: /Tomorrow/ }).click();
            await page.getByText('The boat leaves').waitFor();
            await shot('message');
            await to('/messages');
            await to('/more');
            await to('/lists');
            await page.getByRole('link', { name: /trees/ }).waitFor();
            await shot('lists');
            await page.getByRole('link', { name: /trees/ }).click();
            await page.getByText('Old oak').waitFor();
            await shot('list');
            await press('list_view');
            const sheet = page.getByRole('dialog');
            for (const c of ['tree_name', 'height']) await sheet.getByLabel(c).check();
            await sheet.getByLabel(say('list_group'), { exact: true }).selectOption('height');
            await shot('list-look');
            await sheet.locator('.ui-sheet-actions .ui-button').last().click();
            await page.locator('.a-group button').click();
            await page.getByText('Old oak').first().waitFor();
            await shot('list-columns');
            await page.getByRole('link', { name: 'Old oak' }).click();
            await page.locator('dt', { hasText: 'tree_name' }).waitFor();
            await shot('entry');
            await page.getByRole('link', { name: 'Measure a tall tree' }).click();
            await page.getByRole('alert').waitFor();
            await shot('entry-unoffered');
            await page.goBack();
            // A draft and a finished record about it.
            for (const ready of [false, true]) {
                await page.getByRole('link', { name: 'Visit a tree' }).first().click();
                await press('next');
                await page.getByLabel('Height now').fill('8');
                await press(ready ? 'next' : 'save_and_close');
                if (ready) {
                    await press('finalise');
                    await page.locator('.a-finished').waitFor();
                    await press('close');
                }
                await page.getByRole('heading', { name: say('entry_records') }).waitFor();
            }
            await page.getByText(say('state_sent'), { exact: true }).waitFor();
            await shot('entry-records');
            await page.goBack();
            await page.goBack();
            await to('/more');
            await to('/settings');
            await shot('settings');
            await to('/pin');
            await shot('pin-change');
            await page.goBack();
            await to('/more');
            await to('/about');
            await shot('about');
            await to('/more');
            await to('/leave');
            await shot('leave');
            await press('leave_yes');
            await page.locator('dialog[open]').waitFor();
            await shot('leave-sure');
            await page.keyboard.press('Escape');
            await to('/more');
            await to('/');
        });

        await test.step('keys', async () => {
            await page.getByRole('link', { name: 'Health of mothers' }).click();
            await page.locator('.a-key-list').waitFor();
            await shot('keys');
            await to('/');
        });

        await test.step('locked', async () => {
            const karim = await office.collector(look.language === 'bn' ? 'করিম মিয়া' : 'Karim Mia');
            await page.goto(karim.url);
            await press('join_now');
            await choose();
            await page.getByRole('link', { name: 'Home visit' }).waitFor();
            await to('/more');
            await shot('more-shared');
            await page.reload();
            await pin('111222');
            await press('unlock');
            await expect(page.locator('input[type=password]')).toHaveAttribute('aria-invalid', 'true');
            await shot('lock');
            await press('someone_else');
            await page.locator('dialog[open]').waitFor();
            await shot('lock-who');
            await page.keyboard.press('Escape');
            await press('pin_forgotten');
            await page.locator('dialog[open]').waitFor();
            await shot('lock-forgotten');
            await page.keyboard.press('Escape');
        });

        await test.step('joining again', async () => {
            const { url } = await office.newCode(rina.person);
            await page.goto(url);
            await press('join_now');
            await choose('741963');
            await page.getByLabel(say('earlier_pin')).waitFor();
            await shot('earlier');
            await press('pin_forgotten');
            await shot('earlier-forgotten');
        });

        await test.step('trouble', async () => {
            await office.rules({ min_app: '99.0.0' });
            await to('/');
            await page.clock.setSystemTime(Date.now() + 3 * 86_400_000);
            await sendAll();
            await page.getByText(say('update_needed')).waitFor();
            const more = page.locator('main').getByRole('button').last();
            await shot('notices');
            await more.click();
            await shot('notices-all');
            await page.getByRole('link', { name: 'Home visit' }).click();
            await page.getByRole('alert').waitFor();
            await shot('fill-failed');
            await office.call(`DELETE ${await office.device()}`);
        });
        await her.close();
        page = await her.open();
        await page.addInitScript(() => {
            IDBFactory.prototype.open = () => {
                throw new DOMException('', 'SecurityError');
            };
        });
        await page.reload();
        await page.getByRole('alert').waitFor();
        await shot('no-start');
    });
}

test('an iPhone is asked to put the app on the Home Screen first', async ({ office, phone }) => {
    const agent =
        'Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1';
    const { url } = await office.collector('Rina Das');
    const rina = phone({}, { userAgent: agent });
    const page = await rina.open(url);
    await expect(page.getByText('First put the app on the Home Screen')).toBeVisible();
    await expect(page.getByRole('listitem')).toHaveCount(3);
    await page.screenshot({ path: join(folder, 'iphone-install.png'), fullPage: true });
    // The code has not been used; she may still do without.
    await page.getByRole('button', { name: 'Join in this tab anyway' }).click();
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin();
    await expect(page.getByText('Safari may delete your records')).toBeVisible();
    await page.getByRole('link', { name: 'Show me how' }).click();
    await expect(page.getByRole('heading', { name: 'Put the app on the Home Screen' })).toBeInViewport();
});
