// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { writeFileSync } from 'node:fs';
import AxeBuilder from '@axe-core/playwright';
import { chromium, expect, type Page } from '@playwright/test';
import type { GeoPoint } from '../../src/engine/types';
import { codeOf } from './code.js';
import { bangla, open, show, valueOf, test } from './driver';

/** Answers that come from the device: places, photos, sound, codes. And calendars, chosen by hand. */

const press = (page: Page, name: string | RegExp) => page.getByRole('button', { name, exact: true }).click();
const status = (page: Page) => page.locator('.fill-waiting');
const everything = { form: 'everything' };
const HERE = { latitude: 23.7806, longitude: 90.4074 };

async function inspect(page: Page): Promise<void> {
    const { violations } = await new AxeBuilder({ page: page as never }).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(' | ')}`)).toEqual([]);
}

test.describe('places', () => {
    const place = (page: Page) => valueOf(page, 'house_place') as Promise<GeoPoint | null>;

    test('waits for an exact one, and takes it by itself', async ({ browser }) => {
        const page = await open(browser, everything, {
            phone: true,
            more: { geolocation: { ...HERE, accuracy: 48 } },
        });
        await show(page, 'house_place');
        await press(page, 'Use my location');
        await expect(status(page)).toHaveText('Waiting for a more exact location…');
        await expect(page.locator('.fill-accuracy')).toContainText('Accuracy ± 48 m · Poor');
        expect(await place(page)).toBeNull();
        await inspect(page);
        await page.context().setGeolocation({ ...HERE, accuracy: 4 });
        await expect(page.getByText('Location recorded')).toBeVisible();
        expect(await place(page)).toMatchObject({ lat: 23.7806, lon: 90.4074, acc: 4 });
        await expect(status(page)).toHaveCount(0);
    });

    test('takes one that is less exact when the person says so', async ({ browser }) => {
        const page = await open(browser, everything, {
            more: { geolocation: { ...HERE, accuracy: 150 } },
        });
        await show(page, 'house_place');
        await press(page, 'Use my location');
        await press(page, 'Use this now');
        expect(await place(page)).toMatchObject({ acc: 150 });
        await expect(page.getByText('This location is not exact enough')).toBeVisible();
    });

    test('the form itself says how exact is enough, and how exact is too poor', async ({ browser }) => {
        const page = await open(
            browser,
            { form: 'golden/geo_types' },
            { phone: true, more: { geolocation: { ...HERE, accuracy: 60 } } },
        );
        const well = () => valueOf(page, 'well');
        const poor = page.getByText('This location is not exact enough');
        await show(page, 'well');
        await press(page, 'Use my location');
        await expect(page.getByText('It is recorded by itself at 10 m or better.')).toBeVisible();
        await press(page, 'Use this now');
        expect(await well()).toMatchObject({ acc: 60 });
        await expect(poor).toBeVisible();
        await page.context().setGeolocation({ ...HERE, accuracy: 40 });
        await press(page, 'Record the location again');
        await press(page, 'Use this now');
        expect(await well()).toMatchObject({ acc: 40 });
        await expect(poor).toHaveCount(0);
        await press(page, 'Record the location again');
        await page.context().setGeolocation({ ...HERE, accuracy: 8 });
        await expect(status(page)).toHaveCount(0);
        expect(await well()).toMatchObject({ acc: 8 });
    });

    test('is typed where the browser may not tell, in either digits', async ({ browser }) => {
        const page = await open(browser, everything, { language: 'en', more: { permissions: [] } });
        await show(page, 'house_place');
        // Browsers in a test never ask; they refuse at once or stay silent.
        await page.evaluate(() => {
            const refuse = (_: unknown, no: (e: unknown) => void) => {
                setTimeout(() => no({ code: 1, PERMISSION_DENIED: 1, TIMEOUT: 3 }));
                return 1;
            };
            Object.defineProperty(navigator, 'geolocation', {
                value: { watchPosition: refuse, clearWatch: () => {} },
            });
        });
        await press(page, 'Use my location');
        await expect(page.getByText('The browser may not use your location.')).toBeVisible();
        await press(page, 'Type the coordinates');
        await page.getByRole('textbox', { name: 'Latitude' }).fill(bangla('23.81033'));
        await press(page, 'Next');
        await expect(page.locator('.fill-error')).toContainText('Give both the latitude and the longitude.');
        await page.getByRole('textbox', { name: 'Longitude' }).fill('90.41251 E');
        await press(page, 'Next');
        await expect(page.locator('[data-fill-focus]')).toHaveText(/Point to the pump/);
        expect(await place(page)).toMatchObject({ lat: 23.81033, lon: 90.41251 });
    });

    test('a line is drawn by walking', async ({ browser }) => {
        const page = await open(browser, everything, {
            phone: true,
            more: { geolocation: { ...HERE, accuracy: 5 } },
        });
        await show(page, 'path');
        await press(page, 'Walk along it');
        await expect(status(page)).toHaveText('Recording as you walk');
        const steps = page.locator('.fill-place > [role="status"]');
        await expect(steps).toContainText('1 point');
        const go = async (north: number, accuracy: number) => {
            await page
                .context()
                .setGeolocation({ ...HERE, latitude: HERE.latitude + north / 111_195, accuracy });
            await page.waitForTimeout(150);
        };
        await go(30, 5);
        await expect(steps).toContainText('2 points');
        // Two metres are no step, and a fix that may be 60 m off says nothing.
        await go(32, 5);
        await go(90, 60);
        await go(60, 5);
        await expect(steps).toContainText('3 points · 60 m long');
        await inspect(page);
        await press(page, 'Stop');
        await expect(status(page)).toHaveCount(0);
        expect(await valueOf(page, 'path')).toHaveLength(3);
        await press(page, 'Remove the last point');
        await expect(steps).toContainText('2 points · 30 m long');
        await press(page, 'Remove the last point');
        await press(page, 'Next');
        await expect(page.locator('.fill-error')).toContainText('A line needs at least two points.');
    });

    test('a shape is drawn on the map, with the mouse and with the keyboard', async ({ browser }) => {
        const page = await open(browser, { ...everything, props: { ground: true } });
        await show(page, 'plot');
        const map = page.getByRole('application', { name: 'Map' });
        await expect(page.locator('.fill-map-from')).toHaveText('Invented map');
        await expect.poll(() => page.locator('.fill-map img').count()).toBeGreaterThan(3);
        const { width, height } = (await map.boundingBox())!;
        await map.click({ position: { x: width * 0.3, y: height * 0.3 } });
        await map.click({ position: { x: width * 0.7, y: height * 0.3 } });
        const steps = page.locator('.fill-place > [role="status"]');
        await expect(steps).toContainText('2 points');
        await press(page, 'Next');
        await expect(page.locator('.fill-error')).toContainText('An area needs at least three points.');
        await map.focus();
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('ArrowDown');
        await press(page, 'Put a point in the middle');
        await expect(steps).toContainText(/3 points · .*(m²|ha), .* around/);
        await inspect(page);
        const shape = (await valueOf(page, 'plot')) as GeoPoint[];
        expect(shape).toHaveLength(4);
        expect(shape[3]).toEqual(shape[0]);
        // North is up and east is right.
        expect(shape[1]!.lon).toBeGreaterThan(shape[0]!.lon);
        expect(shape[2]!.lat).toBeLessThan(shape[0]!.lat);
    });
});

test.describe('photos', () => {
    const PLACE = 'place=23.8103,90.4125';
    /** A photo as phones make them: large, with the place in it, lying on its side. */
    const photo = async (page: Page, width = 3000, height = 2000): Promise<Buffer> => {
        const plain = Buffer.from(
            await page.evaluate(
                async ([w, h]) => {
                    const blob = await window.fillTest.picture('photo', w, h, 'image/jpeg');
                    return [...new Uint8Array(await blob.arrayBuffer())];
                },
                [width, height] as const,
            ),
        );
        const exif = Buffer.concat([
            Buffer.from('Exif\0\0MM\0*\0\0\0\x08\0\x01\x01\x12\0\x03\0\0\0\x01\0\x06\0\0\0\0\0\0', 'latin1'),
            Buffer.from(PLACE),
        ]);
        const head = Buffer.from([0xff, 0xe1, 0, exif.length + 2]);
        return Buffer.concat([plain.subarray(0, 2), head, exif, plain.subarray(2)]);
    };
    const bytes = async (page: Page, field: string): Promise<Buffer> =>
        Buffer.from(
            await page.evaluate(async (f) => {
                const node = window.fillTest.session!.find(f);
                const file = node?.kind === 'question' && node.type === 'image' ? node.value : null;
                return [...new Uint8Array(await (await file!.blob())!.arrayBuffer())];
            }, field),
        );
    const sizeOf = (page: Page) =>
        page.locator('.fill-photo img').evaluate(async (img: HTMLImageElement) => {
            await img.decode();
            return [img.naturalWidth, img.naturalHeight];
        });

    test('lose their place, and are made as small as the form asks', async ({ browser }) => {
        const page = await open(browser, everything, { phone: true });
        await show(page, 'house_photo');
        const buffer = await photo(page);
        expect(buffer.includes('23.8103')).toBe(true);
        const file = { name: 'IMG_1.jpg', mimeType: 'image/jpeg', buffer };
        await page.locator('input[type="file"]').last().setInputFiles(file);
        await expect(page.locator('.fill-photo')).toContainText('Hidden location and time taken out');
        // Lying on its side in the file, standing in the answer.
        const [width, height] = await sizeOf(page);
        expect(height).toBe(1024);
        expect(width).toBe(683);
        const kept = await bytes(page, 'house_photo');
        expect(kept.includes('23.8103')).toBe(false);
        expect(kept.length).toBeLessThan(buffer.length);
        await inspect(page);
        await press(page, 'Remove the photo');
        expect(await valueOf(page, 'house_photo')).toBeNull();
    });

    test('that are small enough are not written anew, only cleaned', async ({ browser }) => {
        const page = await open(browser, everything);
        await show(page, 'house_photo');
        const buffer = await photo(page, 900, 600);
        const file = { name: 'IMG_1.jpg', mimeType: 'image/jpeg', buffer };
        await page.locator('input[type="file"]').last().setInputFiles(file);
        await expect(page.locator('.fill-photo img')).toBeVisible();
        const kept = await bytes(page, 'house_photo');
        expect(kept.includes('23.8103')).toBe(false);
        // The picture itself is the same to the last byte, and still the right way up.
        expect(kept.subarray(-5000)).toEqual(buffer.subarray(-5000));
        expect(await sizeOf(page)).toEqual([600, 900]);
    });

    test('that cannot be read are refused in plain words', async ({ browser }) => {
        const page = await open(browser, everything);
        await show(page, 'house_photo');
        const file = { name: 'a.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('no picture') };
        await page.locator('input[type="file"]').last().setInputFiles(file);
        await expect(page.getByRole('alert')).toContainText('This photo cannot be read here.');
        expect(await valueOf(page, 'house_photo')).toBeNull();
    });

    test('a signature can be typed', async ({ browser }) => {
        const page = await open(browser, everything);
        await show(page, 'signature');
        await press(page, 'Sign');
        const sheet = page.getByRole('dialog');
        await expect(sheet.getByRole('button', { name: 'Done' })).toBeDisabled();
        await inspect(page);
        await sheet.getByRole('textbox').fill('রহিমা খাতুন');
        await sheet.getByRole('button', { name: 'Done' }).click();
        await expect(page.getByAltText('The drawing of this answer')).toBeVisible();
        expect(await valueOf(page, 'signature')).toMatchObject({ type: 'image/png' });
    });
});

test.describe('files', () => {
    test('that are too large, empty or of another kind are refused', async ({ browser }) => {
        const page = await open(browser, { ...everything, props: { maxFileBytes: 2000 } });
        await show(page, 'paper');
        await expect(page.getByText('Up to 2 kB.')).toBeVisible();
        const give = (name: string, mimeType: string, size: number) =>
            page
                .locator('input[type="file"]')
                .last()
                .setInputFiles({ name, mimeType, buffer: Buffer.alloc(size, 65) });
        const said = page.getByRole('alert');
        await give('a.pdf', 'application/pdf', 3000);
        await expect(said).toContainText('This is too large. The limit is 2 kB.');
        await give('a.pdf', 'application/pdf', 0);
        await expect(said).toContainText('This file is empty.');
        await give('a.exe', 'application/octet-stream', 100);
        await expect(said).toContainText('This is not the kind of file the question asks for.');
        await give('a.pdf', 'application/pdf', 100);
        await expect(said).toHaveCount(0);
        await expect(page.locator('.fill-photo')).toContainText('File: PDF');
    });
});

test('a form that wants sound in the background says that a browser cannot', async ({ browser }) => {
    const page = await open(browser, { form: 'golden/media_types' });
    await expect(page.getByText('This form is made to record sound in the background.')).toBeVisible();
});

test('a picture whose parts are the choices has nothing but the drawing in it', async ({ browser }) => {
    const page = await open(browser, everything);
    await show(page, 'room');
    const drawing = page.locator('.fill-image-map svg');
    await expect(drawing).toBeVisible();
    expect(await page.title()).not.toBe('bad');
    expect(await drawing.evaluate((svg) => svg.outerHTML)).not.toMatch(/script|onload/);
    await drawing.locator('#shed').click();
    expect(await valueOf(page, 'room')).toBe('shed');
    await expect(page.getByRole('radio', { name: 'Cowshed' })).toBeChecked();
});

test.describe('calendars', () => {
    const choose = async (page: Page, day: string, month: string, year: string) => {
        const [days, months] = [page.locator('select').first(), page.locator('select').last()];
        await days.selectOption({ label: day });
        await months.selectOption({ label: month });
        await page.locator('.fill-parts input').fill(year);
        await page.keyboard.press('Tab');
    };
    test('days are chosen in them, and kept as ordinary dates', async ({ browser }) => {
        const page = await open(browser, everything);
        await show(page, 'day_bangla');
        await choose(page, '1', 'Boishakh', '1433');
        await expect(page.getByText('In the ordinary calendar: Tuesday 14 April 2026')).toBeVisible();
        expect(await valueOf(page, 'day_bangla')).toBe('2026-04-14');
        await show(page, 'day_persian');
        await choose(page, '30', 'Esfand', bangla('1403'));
        expect(await valueOf(page, 'day_persian')).toBe('2025-03-20');
        // The next year has no such day, so it must be chosen again.
        await page.locator('.fill-parts input').fill('1404');
        await press(page, 'Next');
        await expect(page.locator('.fill-error')).toContainText('Fill in every part of the date.');
        expect(await valueOf(page, 'day_persian')).toBeNull();
        await page.locator('select').first().selectOption({ label: '1' });
        expect(await valueOf(page, 'day_persian')).toBe('2026-02-20');
        await show(page, 'day_nepali');
        await press(page, 'Today');
        await expect(page.locator('.fill-parts input')).toHaveValue('2083');
        expect(await valueOf(page, 'day_nepali')).toBe('2026-12-26');
    });
    test('in Bangla, with Bangla digits', async ({ browser }) => {
        const look = { language: 'bn', phone: true } as const;
        const page = await open(browser, { ...everything, options: { language: 'বাংলা (bn)' } }, look);
        await show(page, 'day_bangla');
        await choose(page, '১৬', 'পৌষ', '১৪৩৩');
        await expect(page.getByText(/বৃহস্পতিবার ৩১ ডিসেম্বর ২০২৬/)).toBeVisible();
    });
});

test.describe('codes', () => {
    const TEXT = 'Card 0042 · গ্রাম';

    test('are read from a photo, by the library where the browser has no reader', async ({ browser }) => {
        test.skip(Boolean(process.env.NO_MEDIA), 'the camera stands beside it');
        const page = await open(browser, everything, { more: { permissions: [] } });
        await show(page, 'code');
        await page.evaluate(() => delete (globalThis as { BarcodeDetector?: unknown }).BarcodeDetector);
        await press(page, 'Scan the code');
        const dialog = page.getByRole('dialog');
        const input = dialog.locator('input[type="file"]');
        const png = (buffer: Buffer) => ({ name: 'code.png', mimeType: 'image/png', buffer });
        const empty = await page.evaluate(async () => [
            ...new Uint8Array(await (await window.fillTest.picture('x', 200, 200)).arrayBuffer()),
        ]);
        await input.setInputFiles(png(Buffer.from(empty)));
        await expect(dialog).toContainText('No code was found in this photo.', { timeout: 20_000 });
        const { image } = await codeOf(TEXT);
        await input.setInputFiles(png(Buffer.from(await image!.arrayBuffer())));
        await expect(dialog).toHaveCount(0);
        expect(await valueOf(page, 'code')).toBe(TEXT);
        await expect(page.locator('.fill-code input')).toHaveValue(TEXT);
    });

    test('and photos and sound are taken with the camera and the microphone', async ({
        browserName,
        baseURL,
    }, info) => {
        test.skip(browserName !== 'chromium', 'only Chromium can play a film as its camera');
        // A film of one picture: a QR code on white, as a camera would see it.
        const [w, h, scale] = [640, 480, 12];
        const { symbol } = await codeOf(TEXT);
        const light = Buffer.alloc(w * h, 235);
        const [left, top] = [(w - symbol.width * scale) >> 1, (h - symbol.height * scale) >> 1];
        for (let y = 0; y < symbol.height * scale; y++) {
            for (let x = 0; x < symbol.width * scale; x++) {
                const dot = symbol.data[Math.floor(y / scale) * symbol.width + Math.floor(x / scale)]!;
                if (dot === 0) light[(top + y) * w + left + x] = 16;
            }
        }
        const film = info.outputPath('code.y4m');
        const frame = [Buffer.from('FRAME\n'), light, Buffer.alloc((w * h) / 2, 128)];
        const head = Buffer.from(`YUV4MPEG2 W${w} H${h} F10:1 Ip A1:1 C420mpeg2\n`);
        writeFileSync(film, Buffer.concat([head, ...Array.from({ length: 5 }, () => frame).flat()]));

        const own = await chromium.launch({
            args: [
                '--use-fake-device-for-media-stream',
                '--use-fake-ui-for-media-stream',
                `--use-file-for-fake-video-capture=${film}`,
            ],
        });
        try {
            const page = await open(own, everything, { more: { baseURL: baseURL! } });
            await show(page, 'code');
            await press(page, 'Scan the code');
            // Not the dialog first: before it has opened it is not there either.
            await expect.poll(() => valueOf(page, 'code'), { timeout: 30_000 }).toBe(TEXT);
            await expect(page.getByRole('dialog')).toHaveCount(0);

            await show(page, 'house_photo');
            await press(page, 'Take a photo');
            const camera = page.getByRole('dialog');
            await expect(camera.locator('video')).toBeVisible();
            await inspect(page);
            await camera.getByRole('button', { name: 'Take a photo' }).click();
            await expect(camera).toHaveCount(0);
            await expect(page.locator('.fill-photo img')).toBeVisible();

            await show(page, 'voice');
            await press(page, 'Record sound');
            await expect(page.getByRole('timer')).toHaveText('00:02', { timeout: 10_000 });
            // Going on ends the recording and keeps it.
            await press(page, 'Next');
            await expect(page.locator('[data-fill-focus]')).toHaveText(/Film the well/);
            const sound = (await valueOf(page, 'voice')) as { type: string; size: number };
            expect(sound.type).toMatch(/^audio\/(webm|mp4)$/);
            expect(sound.size).toBeGreaterThan(1000);
        } finally {
            await own.close();
        }
    });
});

test('of thousands of choices only a few are drawn, and all can be found', async ({ browser }) => {
    const page = await open(browser, everything, { phone: true });
    await show(page, 'village');
    const rows = page.locator('.fill-choices input');
    expect(await rows.count()).toBeLessThanOrEqual(80);
    await page.getByRole('searchbox').fill('2987');
    await expect(rows).toHaveCount(1);
    await expect(page.getByRole('status').filter({ hasText: '1' })).toBeAttached();
    await page.locator('.fill-choices label').click();
    await page.getByRole('searchbox').fill('');
    await expect(page.locator('.fill-chosen')).toContainText('Village 2987');
    expect(await valueOf(page, 'village')).toBeTruthy();
});
