// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, type Page, test } from '@playwright/test';
import { open } from './gallery';

const focused = (page: Page) =>
    page.evaluate(() => {
        const el = document.activeElement as HTMLElement;
        return el.getAttribute('aria-label') ?? el.textContent!.trim();
    });

/** The focus must be visible: a ring, or the row that covers the whole of a list item. */
const ringed = (page: Page) =>
    page.evaluate(() => {
        const el = document.activeElement as HTMLElement;
        const box = el.closest('.ui-box') ?? el;
        return (
            parseFloat(getComputedStyle(box).outlineWidth) > 0 &&
            getComputedStyle(box).outlineStyle !== 'none'
        );
    });

test('menu: opens with the arrow, moves, finds by letter, and gives the focus back', async ({ browser }) => {
    const page = await open(browser, 'data');
    const button = page.getByRole('button', { name: 'More options: HH-1240' });
    await button.focus();
    await page.keyboard.press('ArrowDown');
    const menu = page.getByRole('menu');
    await expect(menu).toBeVisible();
    expect(await focused(page)).toBe('Open');
    expect(await ringed(page)).toBe(true);
    await page.keyboard.press('ArrowDown');
    expect(await focused(page)).toBe('Edit');
    await page.keyboard.press('ArrowUp');
    await page.keyboard.press('ArrowUp');
    expect(await focused(page)).toBe('Delete');
    await page.keyboard.press('Home');
    await page.keyboard.press('e');
    expect(await focused(page)).toBe('Edit');
    await page.keyboard.press('Escape');
    await expect(menu).toBeHidden();
    await expect(button).toBeFocused();

    await page.keyboard.press('Enter');
    await expect(menu).toBeVisible();
    await page.keyboard.press('Tab');
    await expect(menu).toBeHidden();
    await expect(page.getByRole('checkbox', { name: 'Select HH-1239' })).toBeFocused();
    await page.context().close();
});

test('dialog: keeps the focus inside, closes on Escape, and gives the focus back', async ({ browser }) => {
    const page = await open(browser, 'components');
    const button = page.getByRole('button', { name: 'Open dialog' });
    await button.press('Enter');
    const dialog = page.getByRole('dialog', { name: 'Invite a person' });
    await expect(dialog.getByRole('textbox', { name: 'E-mail address' })).toBeFocused();
    for (let i = 0; i < 12; i++) {
        await page.keyboard.press('Tab');
        const outside = await page.evaluate(
            () => document.activeElement !== document.body && !document.activeElement!.closest('dialog'),
        );
        expect(outside).toBe(false);
    }
    // Escape closes the list in the dialog first and the dialog next.
    await dialog.getByRole('combobox').focus();
    await page.keyboard.press('ArrowDown');
    await expect(page.getByRole('listbox')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('listbox')).toBeHidden();
    await expect(dialog).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
    await expect(button).toBeFocused();
    await page.context().close();
});

test('dialog: a press outside closes it, letting go of selected text outside does not', async ({
    browser,
}) => {
    const page = await open(browser, 'components');
    await page.getByRole('button', { name: 'Open dialog' }).click();
    const dialog = page.getByRole('dialog', { name: 'Invite a person' });
    const box = (await dialog.getByRole('textbox').first().boundingBox())!;
    await page.mouse.move(box.x + 20, box.y + 20);
    await page.mouse.down();
    await page.mouse.move(5, 5);
    await page.mouse.up();
    await expect(dialog).toBeVisible();
    await page.mouse.click(5, 5);
    await expect(dialog).toBeHidden();
    await page.context().close();
});

test('question: the safe answer has the focus, and typing the name is needed', async ({ browser }) => {
    const page = await open(browser, 'components');
    await page.getByRole('button', { name: 'Ask before deleting' }).press('Enter');
    const dialog = page.getByRole('alertdialog');
    const box = dialog.getByRole('textbox');
    await expect(box).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(box).toHaveAttribute('aria-invalid', 'true');
    await page.keyboard.type('Safe water');
    await page.keyboard.press('Enter');
    await expect(dialog).toBeHidden();
    await expect(page.getByRole('button', { name: 'Ask before deleting' })).toBeFocused();
    await page.context().close();
});

test('combobox: 10,000 choices by keyboard, with only those in view drawn', async ({ browser }) => {
    const page = await open(browser, 'components');
    const box = page.locator('#fields').getByRole('combobox', { name: 'Village' });
    // WebKit does not bring a text box into view when a script gives it the focus, only for the Tab key.
    await box.scrollIntoViewIfNeeded();
    await box.focus();
    await page.keyboard.press('ArrowDown');
    const list = page.getByRole('listbox');
    await expect(list).toBeVisible();
    // The chosen one is pointed at and in view.
    await expect(list.getByRole('option', { selected: true })).toBeInViewport();
    expect(await list.getByRole('option').count()).toBeLessThan(40);

    await page.keyboard.press('PageDown');
    await page.keyboard.press('PageDown');
    await page.keyboard.press('ArrowDown');
    const active = page.locator(`[id="${await box.getAttribute('aria-activedescendant')}"]`);
    await expect(active).toBeInViewport();

    // The list follows the wheel, and stays where it is when the window changes.
    const top = () => list.evaluate((el) => el.scrollTop);
    const before = await top();
    await active.hover();
    // Firefox goes no further than one page at a time.
    for (let i = 1; i <= 10; i++) {
        await page.mouse.wheel(0, 300);
        await expect.poll(top).toBe(before + 300 * i);
    }
    await expect(list.getByRole('option').nth(10)).toBeInViewport();
    await page.evaluate(() => dispatchEvent(new Event('resize')));
    expect(await top()).toBe(before + 3000);
    // The pointer now points at another row, so the arrows go on from there.
    await page.keyboard.press('ArrowDown');

    await page.keyboard.press('ControlOrMeta+a');
    await page.keyboard.type('char 9999');
    await expect(list.getByRole('option')).toHaveCount(1);
    await page.keyboard.press('Enter');
    await expect(box).toHaveValue('Char Badiakhali 9999');
    await expect(list).toBeHidden();
    await expect(box).toBeFocused();

    // Leaving without choosing keeps what was chosen.
    await page.keyboard.type('nothing like this');
    await expect(page.getByText('Nothing matches what you typed.')).toBeVisible();
    await page.keyboard.press('Tab');
    await expect(box).toHaveValue('Char Badiakhali 9999');
    await page.context().close();
});

test('combobox: asks a server and shows what it found', async ({ browser }) => {
    const page = await open(browser, 'components');
    const box = page.getByRole('combobox', { name: 'Person' });
    await box.click();
    await page.keyboard.type('akt');
    await expect(page.getByRole('listbox').getByRole('option')).toHaveCount(2);
    await page.getByRole('option', { name: /Rina Akter/ }).click();
    await expect(box).toHaveValue('Rina Akter');
    await page.context().close();
});

test('table: sorting, choosing rows and scrolling without a mouse', async ({ browser }) => {
    const page = await open(browser, 'data', { size: 'tablet' });
    const table = page.getByRole('table', { name: 'Records' });
    const heading = table.getByRole('columnheader', { name: 'Household head' });
    await heading.getByRole('button').press('Enter');
    await expect(heading).toHaveAttribute('aria-sort', 'ascending');
    await heading.getByRole('button').press('Enter');
    await expect(heading).toHaveAttribute('aria-sort', 'descending');

    await table.getByRole('checkbox', { name: 'Select HH-1238' }).press('Space');
    await expect(page.getByText('1 selected').first()).toBeVisible();
    await expect(table.getByRole('checkbox', { name: 'Select all rows shown' })).toBeChecked({
        indeterminate: true,
    });
    await page.getByRole('button', { name: 'Clear selection' }).press('Enter');
    await expect(page.getByRole('searchbox')).toBeVisible();
    // The focus stays at the table, not at the top of the page.
    expect(await page.evaluate(() => document.activeElement?.className)).toContain('ui-table');

    // The box scrolls with the arrow keys, and the first column stays where it is.
    const scroller = page.getByRole('region', { name: 'Records' });
    const name = table.getByRole('rowheader', { name: 'HH-1240' });
    const before = (await name.boundingBox())!.x;
    await scroller.focus();
    expect(await ringed(page)).toBe(true);
    for (let i = 0; i < 8; i++) await page.keyboard.press('ArrowRight');
    await expect.poll(() => scroller.evaluate((el) => el.scrollLeft)).toBeGreaterThan(100);
    expect((await name.boundingBox())!.x).toBeCloseTo(before, 0);
    await page.context().close();
});

test('table: "Show more" adds rows and hides itself at the end', async ({ browser }) => {
    const page = await open(browser, 'data');
    const table = page.getByRole('table', { name: 'Records' });
    await expect(table.getByRole('row')).toHaveCount(26);
    await page.getByRole('button', { name: 'Show more' }).press('Enter');
    await expect(table.getByRole('row')).toHaveCount(51);
    await expect(page.getByRole('button', { name: 'Show more' })).toBeFocused();
    await page.context().close();
});

test('table: on a phone the rows in view stay where they are when the list gets long', async ({
    browser,
}) => {
    const page = await open(browser, 'data', { size: 'phone' });
    const rows = page.getByRole('list', { name: 'Records' }).getByRole('listitem');
    await expect(rows).toHaveCount(25);
    const top = () => rows.nth(24).evaluate((el) => Math.round(el.getBoundingClientRect().top));
    const more = page.getByRole('button', { name: 'Show more' });
    await more.scrollIntoViewIfNeeded();
    await page.waitForTimeout(100);
    const before = await top();
    await more.press('Enter');
    await expect(rows).toHaveCount(50);
    await page.waitForTimeout(100);
    expect(Math.abs((await top()) - before)).toBeLessThan(2);
    await page.context().close();
});

test('table: a press on a row opens it, a press on its menu does not', async ({ browser }) => {
    const page = await open(browser, 'data');
    await page.getByRole('button', { name: 'More options: HH-1238' }).click();
    await page.keyboard.press('Escape');
    expect(page.url()).toContain('#data');
    await page
        .getByRole('row', { name: /HH-1238/ })
        .getByText('Lakshmipur')
        .click();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('HH-0104');
    await page.context().close();
});

test('calendar: days, weeks and months by keyboard', async ({ browser }) => {
    const page = await open(browser, 'components');
    const field = page.locator('#fields').getByRole('textbox', { name: 'Day of the visit' });
    await page.locator('#fields').getByRole('button', { name: 'Choose a date' }).press('Enter');
    expect(await focused(page)).toBe('Saturday 26 December 2026');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowDown');
    expect(await focused(page)).toBe('Sunday 3 January 2027');
    await page.keyboard.press('PageUp');
    expect(await focused(page)).toBe('Thursday 3 December 2026');
    await page.keyboard.press('Home');
    expect(await focused(page)).toBe('Monday 30 November 2026');
    await page.keyboard.press('Enter');
    await expect(field).toHaveValue('30 November 2026');
    await expect(field).toBeFocused();
    await page.context().close();
});

test('a press beside the buttons of a calendar or a menu does not close it', async ({ browser }) => {
    const page = await open(browser, 'data');
    await page.getByRole('button', { name: 'More options: HH-1240' }).click();
    await page.getByRole('menu').getByRole('separator').click();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('menu')).toBeHidden();

    await page.goto('#components');
    const fields = page.locator('#fields');
    await fields.getByRole('button', { name: 'Choose a date' }).click();
    await page.getByRole('grid').getByRole('columnheader').first().click();
    await expect(page.getByRole('grid')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('grid')).toBeHidden();
    await expect(fields.getByRole('textbox', { name: 'Day of the visit' })).toBeFocused();
    await page.context().close();
});

test('navigation on a phone: the drawer opens, goes and closes', async ({ browser }) => {
    const page = await open(browser, 'home', { size: 'phone' });
    await page.getByRole('button', { name: 'Menu' }).tap();
    const drawer = page.getByRole('dialog', { name: 'Main navigation' });
    await expect(drawer).toBeVisible();
    await drawer.getByRole('link', { name: /Data/ }).tap();
    await expect(drawer).toBeHidden();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Household survey 2026');
    await page.context().close();
});

test('the first Tab offers a way past the navigation', async ({ browser }) => {
    const page = await open(browser, 'data');
    await page.keyboard.press('Tab');
    expect(await focused(page)).toBe('Skip to the main content');
    await page.keyboard.press('Enter');
    expect(await page.evaluate(() => document.activeElement?.id)).toBe('main');
    await page.context().close();
});

test('tooltip: one that the keyboard has opened covers nothing for the mouse', async ({ browser }) => {
    const page = await open(browser, 'components');
    const button = page.getByRole('button', { name: 'With a tooltip' });
    await page.getByRole('button', { name: 'More options' }).first().focus();
    await page.keyboard.press('Tab');
    const tip = page.getByRole('tooltip');
    await expect(tip).toBeVisible();
    const inTheWay = () =>
        tip.evaluate((el) => {
            const { x, y, width, height } = el.getBoundingClientRect();
            return document.elementFromPoint(x + width / 2, y + height / 2) === el;
        });
    expect(await inTheWay()).toBe(false);
    // Once the mouse is on the button, it can also go onto the text, to read it enlarged.
    await button.hover();
    await expect.poll(inTheWay).toBe(true);
    await tip.hover();
    await expect(tip).toBeVisible();

    // It also stays under the mouse when the keyboard comes to the button meanwhile.
    await page.getByRole('button', { name: 'More options' }).first().focus();
    await button.hover();
    await expect(tip).toBeVisible();
    await tip.hover();
    await page.keyboard.press('Tab');
    await expect(button).toBeFocused();
    await page.waitForTimeout(100);
    await expect(tip).toBeVisible();
    expect(await inTheWay()).toBe(true);

    // When it closes under the mouse, and the mouse then goes elsewhere, it covers nothing any more.
    await page.keyboard.press('Escape');
    await expect(tip).toBeHidden();
    await page.mouse.move(5, 5);
    await page.keyboard.press('Shift+Tab');
    await page.keyboard.press('Tab');
    await expect(tip).toBeVisible();
    expect(await inTheWay()).toBe(false);
    await page.context().close();
});

test('tooltip: shows on keyboard focus and closes on Escape', async ({ browser }) => {
    const page = await open(browser, 'components');
    const button = page.getByRole('button', { name: 'With a tooltip' });
    await page.getByRole('button', { name: 'More options' }).first().focus();
    await page.keyboard.press('Tab');
    await expect(button).toBeFocused();
    await expect(page.getByRole('tooltip')).toHaveText('Sent to every phone at its next sync');
    await expect(button).toHaveAccessibleDescription('Sent to every phone at its next sync');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('tooltip')).toBeHidden();
    await page.context().close();
});
