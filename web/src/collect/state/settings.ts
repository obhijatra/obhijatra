// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref, watch } from 'vue';
import type { Policy } from '@/device';
import { engine } from './app';

// What the person set for themselves and what their organisation decided, for the store that is open.

/** The rules of the organisation; null until they are read. */
export const policy = ref<Policy | null>(null);
/** Swiping goes from question to question. */
export const swipe = ref(false);
/** Large files are to wait for Wi-Fi: the organisation says so, or the person. */
export const wifiOnly = ref(false);
/** After so many milliseconds the app looks for news by itself. */
export const newsEvery = ref(0);
/** How the drafts are sorted. */
export const draftOrder = ref<DraftOrder>('changed');
type DraftOrder = 'changed' | 'name';

/** The browser says what kind of line there is. Only those on Android do. */
export const knowsLine = (navigator as { connection?: { type?: string } }).connection?.type !== undefined;

watch(
    engine,
    (now, _, onCleanup) => {
        if (!now) return;
        const { vault } = now;
        const read = async () => {
            policy.value = await vault.policy();
            swipe.value = (await vault.library.setting<boolean>('swipe')) ?? false;
            wifiOnly.value = policy.value.media_network === 'wifi' || (await vault.wifiOnly());
            newsEvery.value = await vault.newsEvery();
            draftOrder.value = (await vault.library.setting<DraftOrder>('draft-order')) ?? 'changed';
        };
        // Locked in the middle: it is read again after the next unlock.
        const again = () => void read().catch(() => {});
        again();
        onCleanup(
            vault.subscribe((topics) => (topics.includes('settings') || topics.includes('forms')) && again()),
        );
    },
    { immediate: true },
);

export async function setSwipe(on: boolean): Promise<void> {
    await engine.value?.vault.library.setSetting('swipe', on);
}

export async function setWifiOnly(on: boolean): Promise<void> {
    await engine.value?.vault.setWifiOnly(on);
}

export async function setNewsEvery(ms: number): Promise<void> {
    await engine.value?.vault.setNewsEvery(ms);
}

export async function setDraftOrder(order: DraftOrder): Promise<void> {
    await engine.value?.vault.library.setSetting('draft-order', order);
}
