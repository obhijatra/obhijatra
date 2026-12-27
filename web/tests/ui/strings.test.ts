// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom
import { beforeEach, expect, test, vi } from 'vitest';

// Each test starts like a new page: what is loaded and chosen lives in the modules.
async function page(languages: string[]) {
    vi.resetModules();
    Object.defineProperty(navigator, 'languages', { value: languages, configurable: true });
    const i18n = await import('@/lib/i18n');
    const { errors, errorText, fieldErrors } = await import('@/lib/i18n/errors');
    const { ApiError } = await import('@/lib/api/client');
    return { ...i18n, errors, errorText, fieldErrors, ApiError };
}

beforeEach(() => localStorage.clear());

test('starts in the language of the browser and says so on the page', async () => {
    const { startStrings, common, locale } = await page(['bn-BD', 'en']);
    await startStrings([common]);
    expect(locale.value).toBe('bn');
    expect(document.documentElement.lang).toBe('bn-BD');
    expect(common('cancel')).toBe('বাতিল');
});

test('uses the language of the server when the browser asks for neither', async () => {
    const { startStrings, common, locale } = await page(['fr-FR']);
    await startStrings([common], 'bn');
    expect(locale.value).toBe('bn');
});

test('switching fetches the wording first and is remembered', async () => {
    const first = await page(['en-GB']);
    await first.startStrings([first.common]);
    expect(first.common('cancel')).toBe('Cancel');
    const switched = first.setLocale('bn');
    expect(first.common('cancel')).toBe('Cancel');
    await switched;
    expect(first.common('selected', { n: 12 })).toContain('১২');

    const later = await page(['en-GB']);
    await later.startStrings([later.common]);
    expect(later.locale.value).toBe('bn');
});

test('the last choice wins when two are made quickly', async () => {
    const { startStrings, setLocale, common, locale } = await page(['en']);
    await startStrings([common]);
    await Promise.all([setLocale('bn'), setLocale('en')]);
    expect(locale.value).toBe('en');
});

test('works where storage is blocked', async () => {
    const { startStrings, setLocale, common, locale } = await page(['en']);
    const blocked = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
        throw new DOMException('blocked', 'SecurityError');
    });
    const full = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError');
    });
    await startStrings([common]);
    await setLocale('bn');
    expect(locale.value).toBe('bn');
    blocked.mockRestore();
    full.mockRestore();
});

test('every error has a text, also one this version has never heard of', async () => {
    const { startStrings, common, errors, errorText, fieldErrors, ApiError } = await page(['en']);
    await startStrings([common, errors]);
    expect(errorText(new ApiError(0, 'no_connection'))).toContain('internet');
    expect(errorText(new ApiError(502, 'something_new'))).toBe(errors('internal'));
    expect(errorText(new TypeError('x is undefined'))).toBe(errors('unknown'));
    const refused = new ApiError(400, 'invalid', { email: 'email_invalid', name: 'something_new' });
    expect(fieldErrors(refused)).toEqual({
        email: errors('email_invalid'),
        name: errors('field_invalid'),
    });
});
