// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readonly, ref, shallowReactive } from 'vue';
import { formatNumber, pluralOf } from './format';
import { digits, locale, LOCALES, switchDigits, switchLocale, type Digits, type Locale } from './locale';
import { type Args, parse, type Part, pieces } from './message';

type Catalogue = Record<string, string>;

// One small file per area and language, fetched when the area is first needed.
const files = import.meta.glob<Catalogue>('../../../../strings/*.{en,bn}.json', { import: 'default' });

const catalogues = shallowReactive(new Map<string, Catalogue>());
const wanted = new Set<string>();
const parsed = new Map<string, Part[]>();

const rules = { number: (n: number) => formatNumber(n), plural: pluralOf };

export interface Strings<K extends string> {
    /** The wording for a key in the current language, with its values filled in. */
    (key: K, args?: Args): string;
    has(key: string): key is K;
    /** The wording in pieces, for <Phrase>: names without a value stay as { name }. */
    pieces(key: K, args?: Args): (string | { name: string })[];
    /** Fetches this area's wording. Await it before showing anything that uses it. */
    load(): Promise<void>;
}

/**
 * The wording of one area, strings/<area>.en.json and strings/<area>.bn.json:
 *
 *     import type en from '../../../strings/console.en.json';
 *     export const t = strings<typeof en>('console');
 *
 * Keys are checked against the English file when the code is compiled.
 */
export function strings<T extends object>(area: string): Strings<keyof T & string> {
    type K = keyof T & string;
    const now = () => catalogues.get(`${area}.${locale.value}`);

    const filled = (key: K, args: Args) => {
        const source = now()?.[key];
        if (source === undefined) {
            if (import.meta.env.DEV) console.error(`No wording for ${area}: ${key} (${locale.value})`);
            return [key];
        }
        let parts = parsed.get(source);
        if (!parts) parsed.set(source, (parts = parse(source)));
        return pieces(parts, args, rules);
    };

    const t = (key: K, args: Args = {}) =>
        filled(key, args)
            .map((p) => (typeof p === 'string' ? p : `{${p.name}}`))
            .join('');

    return Object.assign(t, {
        has: (key: string): key is K => Object.hasOwn(now() ?? {}, key),
        pieces: (key: K, args: Args = {}) => filled(key, args),
        load: async () => {
            wanted.add(area);
            // The person may change the language while the file is on its way.
            while (!now()) await fetchArea(area, locale.value);
        },
    });
}

async function fetchArea(area: string, l: Locale): Promise<void> {
    const name = `${area}.${l}`;
    if (catalogues.has(name)) return;
    const file = files[`../../../../strings/${name}.json`];
    if (!file) throw new Error(`There is no strings/${name}.json`);
    catalogues.set(name, await file());
}

const LANGUAGE_KEY = 'obhijatra.language';
const DIGITS_KEY = 'obhijatra.digits';

function stored(key: string): string | null {
    try {
        return localStorage.getItem(key);
    } catch {
        return null;
    }
}

function store(key: string, value: string): void {
    try {
        localStorage.setItem(key, value);
    } catch {
        // The choice then lasts until the page is closed.
    }
}

const known = (l: string | null | undefined): Locale | undefined => LOCALES.find((x) => x === l);

let latest = 0;

async function change(l: Locale): Promise<void> {
    const mine = ++latest;
    await Promise.all([...wanted].map((area) => fetchArea(area, l)));
    if (mine !== latest) return;
    switchLocale(l);
    document.documentElement.lang = l === 'en' ? 'en-GB' : 'bn-BD';
}

const choices = ref(0);
/** Goes up each time the person chooses a language, also when it is the one they already see. */
export const localeChoices = readonly(choices);

/** Switches the language once its wording has arrived, and remembers it on this device. */
export async function setLocale(l: Locale): Promise<void> {
    await followLocale(l);
    choices.value++;
}

/** The same for a language that was chosen elsewhere, for example on the person's account. */
export async function followLocale(l: string): Promise<void> {
    const wanted = known(l);
    if (!wanted) return;
    await change(wanted);
    store(LANGUAGE_KEY, wanted);
}

/** The language that belongs to what is on screen. The person's own choice on this device stays as it is. */
export async function showLocale(l: string): Promise<void> {
    const wanted = known(l);
    if (wanted) await change(wanted);
}

/** The same, unless the person has chosen a language here. */
export async function suggestLocale(l: string): Promise<void> {
    if (!known(stored(LANGUAGE_KEY))) await showLocale(l);
}

/** ০-৯ or 0-9 while reading Bangla. */
export function setDigits(d: Digits): void {
    switchDigits(d);
    store(DIGITS_KEY, d);
}

/**
 * Chooses the first language and fetches the wording of the given areas. In order: what the person
 * chose on this device, what the browser asks for, `fallback` (the server's own language), English.
 */
export async function startStrings(areas: Pick<Strings<never>, 'load'>[], fallback?: string): Promise<void> {
    if (stored(DIGITS_KEY) === 'latin') switchDigits('latin');
    const asked = navigator.languages.map((l) => known(l.slice(0, 2).toLowerCase())).find(Boolean);
    await change(known(stored(LANGUAGE_KEY)) ?? asked ?? known(fallback) ?? 'en');
    await Promise.all(areas.map((a) => a.load()));
}

export { digits, locale, LOCALES, type Digits, type Locale };
