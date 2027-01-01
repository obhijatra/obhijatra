// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { Desk } from '../console/forms-kit';
import { answer, expect, kept, next, PublicLink, saved, send, start, test } from './link';

// Answering a form by a link, without an account.

test('somebody without an account answers a form, and then another one', async ({ office, open }) => {
    const link = await PublicLink.make(office, {
        intro: 'We ask about every tube well in the ward.\nIt takes three minutes.',
        thanks: 'The results are read out at the next meeting.',
        follow: 'https://example.org/wells?from=form',
    });
    const page = await open(null, link.address, { size: 'phone' });
    await expect(page.getByRole('heading', { name: 'Tube wells' })).toBeVisible();
    await expect(page.getByText('It takes three minutes.')).toBeVisible();
    await expect(page.getByText('Nothing shows who you are, unless you write it yourself.')).toBeVisible();
    await expect(page).toHaveTitle('Tube wells · Gaibandha field office');
    await start(page);
    await answer(page);
    await send(page);
    await expect(page.getByRole('heading', { name: 'Thank you' })).toBeFocused();
    await expect(page.getByText('The results are read out at the next meeting.')).toBeVisible();
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    const on = page.getByRole('link', { name: 'Go on to example.org' });
    await expect(on).toHaveAttribute('href', 'https://example.org/wells?from=form');
    await expect(on).toHaveAttribute('rel', /noreferrer/);

    await page.getByRole('button', { name: 'Fill in another one' }).click();
    await answer(page, 'Karim Uddin', '85');
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    const records = await link.records();
    expect(records).toHaveLength(2);
    expect(records.map((r) => r.data)).toEqual(
        expect.arrayContaining([
            expect.objectContaining({ owner: 'Karim Uddin', depth: 85, state: 'good' }),
            expect.objectContaining({ owner: 'Rahima Khatun', depth: 120, state: 'good' }),
        ]),
    );
    expect(records[0]).toMatchObject({
        record: { source: 'public', link_name: 'Poster at the market' },
    });
    // No cookie, and nothing about who it was.
    expect(await page.context().cookies()).toEqual([]);
});

test('unfinished answers wait in the browser, for one tab at a time', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const page = await open(null, link.address);
    await start(page);
    await page.getByLabel('Who owns the tube well?').fill('Rahima Khatun');
    await next(page);
    await page.getByLabel('How deep is it, in feet?').fill('120');
    await page.keyboard.press('Tab');
    await next(page);
    await saved(page, '120');

    const other = await page.context().newPage();
    await other.goto(link.address);
    await expect(other.getByText('One form you have begun is open in another tab.')).toBeVisible();
    await expect(other.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
    await other.close();

    await page.reload();
    await expect(page.getByRole('heading', { name: 'You have begun already' })).toBeVisible();
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.getByRole('radio', { name: 'Dry in spring' }).check();
    await next(page);
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    const [record] = await link.records();
    expect(record!.data).toMatchObject({ owner: 'Rahima Khatun', depth: 120, state: 'dry' });
    await page.reload();
    await expect(page.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
    await expect(page.getByText('You have begun already')).toHaveCount(0);
});

test('on a shared computer unfinished answers can be deleted, or are never kept', async ({
    office,
    open,
}) => {
    const link = await PublicLink.make(office);
    const page = await open(null, link.address);
    await start(page);
    await page.getByLabel('Who owns the tube well?').fill('Rahima Khatun');
    await next(page);
    await saved(page, 'Rahima Khatun');
    await page.reload();
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByText('You have begun already')).toHaveCount(0);
    await page.reload();
    await expect(page.getByRole('button', { name: 'Start', exact: true })).toBeVisible();

    await link.change({ keep_drafts: false });
    await page.reload();
    await expect(page.getByText('Unfinished answers are not kept.')).toBeVisible();
    await start(page);
    await page.getByLabel('Who owns the tube well?').fill('Rahima Khatun');
    await next(page);
    expect(await kept(page)).not.toContain('Rahima');
    page.once('dialog', (d) => void d.accept());
    await page.reload();
    await expect(page.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
    await expect(page.getByText('You have begun already')).toHaveCount(0);
});

test('a link that takes one answer from each browser', async ({ office, open }) => {
    const link = await PublicLink.make(office, { mode: 'once' });
    const page = await open(null, link.address);
    await start(page);
    await answer(page);
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Fill in another one' })).toHaveCount(0);
    await page.reload();
    await expect(page.getByRole('heading', { name: 'You have answered already' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Start', exact: true })).toHaveCount(0);
});

test('a link for one person knows the first answers and is used once', async ({ office, open }) => {
    const desk = await Desk.open(office, 'Wells by name');
    const list = await office.call('POST /api/v1/projects/{project}/lists', {
        path: { project: desk.project },
        body: {
            name: 'owners',
            title: 'Owners',
            properties: ['depth'],
            settings: {
                access: 'all',
                property: '',
                person_property: '',
                approval: false,
                conflicts: 'newest',
            },
        },
    });
    await office.call('POST /api/v1/lists/{list}/rows', {
        path: { list: list.id },
        body: { label: 'Rina Das', data: { depth: '95' } } as never,
    });
    const link = await PublicLink.make(
        office,
        { mode: 'person', list: list.id, prefill: { owner: 'label', depth: 'depth' } },
        { desk },
    );
    const path = { link: link.out.id };
    expect(await office.call('POST /api/v1/links/{link}/people', { path })).toMatchObject({ made: 1 });
    const { people } = await office.call('GET /api/v1/links/{link}/people', { path });
    const { pathname, hash } = new URL(people[0]!.url);
    const page = await open(null, pathname + hash);
    await expect(page.getByText('This link was made for one person')).toBeVisible();
    await start(page);
    await expect(page.getByLabel('Who owns the tube well?')).toHaveValue('Rina Das');
    await next(page);
    await expect(page.getByLabel('How deep is it, in feet?')).toHaveValue('95');
    await next(page);
    await page.getByRole('radio', { name: 'It is broken' }).check();
    await next(page);

    // A letter was shared by a family, and both open it.
    const second = await open(null, pathname + hash);
    await start(second);
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    await next(second);
    await next(second);
    await next(second);
    await send(second);
    await expect(second.getByRole('heading', { name: 'Your answers could not be sent.' })).toBeVisible();
    await expect(second.getByText('This link has been used already.')).toBeVisible();
    await second.reload();
    await expect(second.getByRole('heading', { name: 'You have answered already' })).toBeVisible();
    await second.getByRole('button', { name: 'Delete' }).click();
    await second.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expect(second.getByText('One form waits to be sent')).toHaveCount(0);
    const records = await link.records();
    expect(records).toHaveLength(1);
    expect(records[0]).toMatchObject({ link_person: 'Rina Das' });
});

test('a sum keeps simple programs out, in the digits of either language', async ({ office, open }) => {
    const link = await PublicLink.make(office, { question: true });
    const page = await open(null, `${link.address}?lang=bn`);
    const label = page.getByLabel(/কত\?/);
    await expect(label).toBeVisible();
    const sum = async (off = 0) => {
        const text = await page.getByText(/কত\?/).innerText();
        const [a, b] = [...text.matchAll(/[০-৯]+/g)].map(([n]) =>
            Number(n.replace(/./g, (d) => String('০১২৩৪৫৬৭৮৯'.indexOf(d)))),
        );
        return String(a! + b! + off).replace(/\d/g, (d) => '০১২৩৪৫৬৭৮৯'[Number(d)]!);
    };
    await label.fill('অনেক');
    await page.keyboard.press('Enter');
    await expect(page.getByText('ফলটি সংখ্যায় লিখুন।')).toBeVisible();
    await label.fill(await sum(1));
    await page.keyboard.press('Enter');
    await expect(page.getByText('উত্তরটি ঠিক হয়নি।')).toBeVisible();
    await expect(label).toHaveValue('');
    await label.fill(await sum());
    await page.keyboard.press('Enter');
    // The form speaks the language of the address too.
    await expect(page.getByLabel('নলকূপটি কার?')).toBeVisible();
});

test('first answers and the language come with the address', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const more = new URLSearchParams([
        ['lang', 'bn'],
        ['d[owner]', 'রহিমা & sons'],
        ['d[/data/depth]', '140'],
        ['d[nobody_asks]', 'x'],
    ]);
    const page = await open(null, `${link.address}?${more}`);
    await expect(page.locator('html')).toHaveAttribute('lang', 'bn-BD');
    // The address says more than the form will ask, and whoever opens it reads that before they begin.
    await expect(page.getByText('কিছুতেই বোঝা যায় না আপনি কে')).toHaveCount(0);
    await expect(page.getByText('সেগুলো থেকে বোঝা যেতে পারে আপনি কে')).toBeVisible();
    for (const given of ['owner: রহিমা & sons', 'depth: 140', 'nobody_asks: x'])
        await expect(page.getByRole('listitem').filter({ hasText: given })).toBeVisible();
    await page.getByRole('button', { name: 'শুরু করুন' }).click();
    await expect(page.getByLabel('নলকূপটি কার?')).toHaveValue('রহিমা & sons');
    await page.getByRole('button', { name: 'পরের', exact: false }).click();
    await expect(page.getByLabel('কত ফুট গভীর?')).toHaveValue('১৪০');
});

test('why a link does not open', async ({ office, open }) => {
    const link = await PublicLink.make(office, { thanks: 'x' });
    const page = await open(null, '/f/');
    await expect(page.getByRole('heading', { name: 'Open the whole link' })).toBeVisible();
    await page.goto('/f/#aaaaaaaaaaaaaaaaaaaaaa');
    await expect(page.getByText('This link does not work any more.')).toBeVisible();
    await link.status('paused');
    await page.goto(link.address);
    await expect(page.getByText('This form takes no answers at the moment.')).toBeVisible();
    await link.status('active');
    await page.getByRole('button', { name: 'Try again' }).click();
    await expect(page.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
    await link.change({ opens_at: Date.UTC(2040, 0, 5, 4) });
    await page.reload();
    await expect(page.getByText('It opens on 5 January 2040, 10:00.')).toBeVisible();
    await link.change({ opens_at: 0, closes_at: Date.now() - 1000 });
    await page.reload();
    await expect(page.getByText('This form is closed')).toBeVisible();
    await link.status('revoked');
    await page.reload();
    await expect(page.getByText('This link does not work any more.')).toBeVisible();
});

test('an encrypted form is sealed to the keys of the organisation', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const recipient = await identityToRecipient(await generateHybridIdentity());
    await office.put('PUT /api/v1/forms/{form}/encryption', {
        path: { form: link.form },
        body: { mode: 'e2ee', recipients: [recipient] } as never,
    });
    const page = await open(null, link.address);
    await expect(page.getByText('the server cannot.')).toBeVisible();
    await start(page);
    await answer(page);
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    const [record] = await link.records();
    expect(record!.record).toMatchObject({ sealed: true, quarantine: '' });
    expect(JSON.stringify(record)).not.toContain('Rahima');
});

test('the form in a frame of another website', async ({ office, open, site }) => {
    const link = await PublicLink.make(office);
    const page = await open(null, '/live/');
    // A page of somebody else: another name for the same computer.
    const { port } = new URL(site.url);
    await page.route(`http://localhost:${port}/village.html`, (route) =>
        route.fulfill({
            contentType: 'text/html',
            body: `<!DOCTYPE html><title>Our village</title><h1>Our village</h1><iframe title="Form" width="380" height="700" src="${site.url}${link.address}"></iframe>`,
        }),
    );
    await page.goto(`http://localhost:${port}/village.html`);
    const form = page.frameLocator('iframe');
    await form.getByRole('button', { name: 'Start', exact: true }).click();
    await form.getByLabel('Who owns the tube well?').fill('Rahima Khatun');
    await form.getByRole('button', { name: 'Next', exact: true }).click();
    await form.getByRole('button', { name: 'Next', exact: true }).click();
    await form.getByRole('button', { name: 'Next', exact: true }).click();
    await form.getByRole('button', { name: 'Send', exact: true }).click();
    await expect(form.getByText('Your answers have arrived.')).toBeVisible();
    expect(await link.records()).toHaveLength(1);
});
