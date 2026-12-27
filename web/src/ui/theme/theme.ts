// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, reactive, readonly, shallowRef, watchEffect } from 'vue';

/** Text sizes a person can choose, in per cent of what the browser is set to. */
export const TEXT_SIZES = [100, 115, 130, 160, 200] as const;
export type TextSize = (typeof TEXT_SIZES)[number];
export type Scheme = 'light' | 'dark' | 'light-hc' | 'dark-hc';

export interface Appearance {
    /** null follows the phone or computer. */
    scheme: 'light' | 'dark' | null;
    contrast: 'normal' | 'high' | null;
    text: TextSize;
}

const KEY = 'obhijatra.appearance';
const chosen = reactive<Appearance>({ scheme: null, contrast: null, text: 100 });
const system = reactive({ dark: false, contrast: false });

function read(): void {
    let v: Partial<Record<keyof Appearance, unknown>> = {};
    try {
        v = (JSON.parse(localStorage.getItem(KEY) ?? '{}') ?? {}) as typeof v;
    } catch {
        // Storage is blocked or holds something else: follow the system.
    }
    chosen.scheme = v.scheme === 'light' || v.scheme === 'dark' ? v.scheme : null;
    chosen.contrast = v.contrast === 'normal' || v.contrast === 'high' ? v.contrast : null;
    chosen.text = TEXT_SIZES.find((t) => t === v.text) ?? 100;
}

/** What the person chose; every part is "follow the system" until they do. */
export const appearance = readonly(chosen);

/** A look that belongs to the page and not to the person, such as that of the screen in a room. */
const given = shallowRef<{ scheme: Scheme; fontSize: string } | null>(null);
export function giveLook(look: typeof given.value): void {
    given.value = look;
}

/** The colour scheme on screen now. */
export const scheme = computed<Scheme>(() => {
    if (given.value) return given.value.scheme;
    const dark = chosen.scheme ? chosen.scheme === 'dark' : system.dark;
    const high = chosen.contrast ? chosen.contrast === 'high' : system.contrast;
    return `${dark ? 'dark' : 'light'}${high ? '-hc' : ''}`;
});

export function setAppearance(change: Partial<Appearance>): void {
    Object.assign(chosen, change);
    try {
        localStorage.setItem(KEY, JSON.stringify(chosen));
    } catch {
        // The choice then lasts until the page is closed.
    }
}

let started = false;

/** Keeps the page in step with the choice, the system and other open tabs. Call once at start-up. */
export function startAppearance(): void {
    if (started) return;
    started = true;
    read();
    const dark = matchMedia('(prefers-color-scheme: dark)');
    const contrast = matchMedia('(prefers-contrast: more)');
    // Windows contrast themes report "more contrast" too, but bring their own colours.
    const forced = matchMedia('(forced-colors: active)');
    const look = () => {
        system.dark = dark.matches;
        system.contrast = contrast.matches && !forced.matches;
    };
    look();
    for (const q of [dark, contrast, forced]) q.addEventListener('change', look);
    window.addEventListener('storage', (e) => {
        if (e.key === KEY || e.key === null) read();
    });

    let bar = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
    if (!bar) {
        bar = document.createElement('meta');
        bar.name = 'theme-color';
        document.head.append(bar);
    }
    const themeColour = bar;
    watchEffect(() => {
        const root = document.documentElement;
        root.dataset.kdsScheme = scheme.value;
        root.style.fontSize = given.value?.fontSize ?? (chosen.text === 100 ? '' : `${chosen.text}%`);
        themeColour.content = getComputedStyle(root).getPropertyValue('--kds-color-surface').trim();
    });
}
