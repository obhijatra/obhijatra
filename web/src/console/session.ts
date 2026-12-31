// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, shallowRef, watch } from 'vue';
import { ApiError, call, sendAs } from '@/lib/api/client';
import type { Me, Status } from '@/lib/api/types.gen';
import { followLocale, locale, localeChoices, LOCALES } from '@/lib/i18n';
import { meets, type Need } from './area';

const now = shallowRef<Me | null>(null);

/** What anybody may know about the server; fetched only while nobody is signed in. */
export const status = shallowRef<Status | null>(null);

/** The signed-in person, or null. */
export const me = computed(() => now.value);

/** The signed-in person, for pages that are shown only to somebody signed in. */
export function person(): Me {
    if (!now.value) throw new Error('Nobody is signed in');
    return now.value;
}

/** Whether the person may do this on the whole site. For one project ask useProject().can. */
export const can = (need: Need): boolean => meets(now.value?.can ?? [], need);

/** The languages this server offers. */
export const languages = computed(() => {
    const offered = now.value?.site.languages ?? status.value?.languages ?? [];
    const known = LOCALES.filter((l) => offered.includes(l));
    return known.length ? known : undefined;
});

sendAs(() => now.value?.id);

export const siteName = computed(() => now.value?.site.name ?? status.value?.name ?? '');

let started: Promise<void> | undefined;

/** Finds out who is signed in, once. */
export function start(): Promise<void> {
    started ??= look().catch((e: unknown) => {
        started = undefined;
        throw e;
    });
    return started;
}

async function look(): Promise<void> {
    try {
        await enter(await call('GET /api/v1/me', { background: true }));
    } catch (e) {
        if (!(e instanceof ApiError) || e.code !== 'sign_in') throw e;
        status.value = await call('GET /api/v1/status', { background: true });
    }
}

/** Takes in who has just signed in, or what has changed about them. */
export async function enter(who: Me): Promise<void> {
    now.value = who;
    tell(who.id);
    // Somebody who has just chosen a language, perhaps on the sign-in page, means it.
    if (localeChoices.value > 0) keepLanguage();
    else await followLocale(who.language);
}

/** Asks the server again who this is and what they may do. */
export async function refresh(): Promise<void> {
    await enter(await call('GET /api/v1/me', { background: true }));
}

/** The language of the account is the one on screen, on every computer the person uses. */
function keepLanguage(): void {
    const who = now.value;
    const language = locale.value;
    if (!who || who.language === language || !who.site.languages.includes(language)) return;
    call('PATCH /api/v1/me', { body: { language }, background: true })
        .then((saved) => (now.value = saved))
        .catch(() => {
            // It is tried again with the next change; on this device the choice holds either way.
        });
}
watch(localeChoices, keepLanguage);

/** Whose browser this is now: the ID of the account, or '' after signing out. For the other tabs. */
const HERE = 'obhijatra.person';

function tell(id: string): void {
    try {
        localStorage.setItem(HERE, id);
    } catch {
        // Other tabs then find out at their next request.
    }
}

function told(): string | null {
    try {
        return localStorage.getItem(HERE);
    } catch {
        return null;
    }
}

/** Signs out in this browser. The page is loaded afresh, so that nothing of the person stays in it. */
export async function signOut(): Promise<void> {
    try {
        await call('POST /api/v1/logout', { background: true });
    } catch (e) {
        if (!(e instanceof ApiError) || e.code !== 'sign_in') throw e;
    }
    tell('');
    location.assign('/sign-in');
}

let leaving = false;

/**
 * Loads the website for the person who has signed in here instead. What was not saved belongs to
 * somebody who is gone, so no page may hold this up with a question.
 */
export function leave(): void {
    if (leaving) return;
    leaving = true;
    window.addEventListener('beforeunload', (e) => e.stopImmediatePropagation(), { capture: true });
    location.assign('/');
}

/** Closes the pages of somebody who is gone: in other tabs, and those that Back would bring back. */
export function followPerson(): void {
    window.addEventListener('storage', (e) => {
        if (e.key !== HERE || !now.value || e.newValue === now.value.id) return;
        if (e.newValue) leave();
        else location.assign('/sign-in');
    });
    window.addEventListener('pageshow', (e) => {
        if (!e.persisted || !now.value || told() === now.value.id) return;
        document.documentElement.style.display = 'none';
        location.reload();
    });
}
