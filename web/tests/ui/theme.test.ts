// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom
import { nextTick } from 'vue';
import { beforeEach, expect, test, vi } from 'vitest';
import boot from '@/ui/theme/boot.js?raw';

const root = document.documentElement;

function system(settings: { dark?: boolean; contrast?: boolean; forced?: boolean }) {
    vi.stubGlobal('matchMedia', (query: string) => ({
        matches:
            (query.includes('dark') && !!settings.dark) ||
            (query.includes('contrast') && !!settings.contrast) ||
            (query.includes('forced') && !!settings.forced),
        addEventListener() {},
        removeEventListener() {},
    }));
}

beforeEach(() => {
    localStorage.clear();
    root.removeAttribute('data-kds-scheme');
    root.style.fontSize = '';
});

// The script that runs before the first paint and the module that takes over must always agree, or
// the page would change its colours in front of the reader.
test.each([
    [null, {}, 'light'],
    [null, { dark: true }, 'dark'],
    [null, { dark: true, contrast: true }, 'dark-hc'],
    [null, { contrast: true, forced: true }, 'light'],
    ['{"scheme":"light"}', { dark: true }, 'light'],
    ['{"scheme":"dark","contrast":"high","text":130}', {}, 'dark-hc'],
    ['{"contrast":"normal"}', { contrast: true }, 'light'],
    ['{"scheme":"purple","text":7}', {}, 'light'],
    ['null', { dark: true }, 'dark'],
    ['not json', {}, 'light'],
])('chosen %s, system %o: %s', async (stored, settings, expected) => {
    if (stored) localStorage.setItem('obhijatra.appearance', stored);
    system(settings);

    // The file as a page runs it: a plain script, not a module.
    new Function(boot)();
    expect(root.dataset.kdsScheme).toBe(expected);
    const size = root.style.fontSize;

    vi.resetModules();
    const { startAppearance, setAppearance } = await import('@/ui/theme/theme');
    startAppearance();
    expect(root.dataset.kdsScheme).toBe(expected);
    expect(root.style.fontSize).toBe(size);

    setAppearance({ scheme: 'dark', contrast: 'high', text: 160 });
    await nextTick();
    expect(root.dataset.kdsScheme).toBe('dark-hc');
    expect(root.style.fontSize).toBe('160%');
    new Function(boot)();
    expect(root.dataset.kdsScheme).toBe('dark-hc');
});
