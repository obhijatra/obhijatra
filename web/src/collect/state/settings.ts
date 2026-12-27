// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, ref, watch } from 'vue';
import type { Policy } from '@/device';
import { engine } from './app';

// What the person set for themselves and what their organisation decided, for the store that is open.

/** The rules of the organisation; null until they are read. */
export const policy = ref<Policy | null>(null);
/** Swiping goes from question to question. */
export const swipe = ref(false);
/** Large files are to wait for Wi-Fi: the organisation says so, or the person. */
export const wifiOnly = ref(false);

/** What kind of line there is. Only browsers on Android say it. */
const line = (navigator as { connection?: EventTarget & { type?: string } }).connection;
export const knowsLine = line?.type !== undefined;
const mobile = ref(false);
const look = () => (mobile.value = line?.type === 'cellular');
look();
line?.addEventListener('change', look);
/** Large files are waiting for Wi-Fi now. */
export const filesHeld = computed(() => wifiOnly.value && mobile.value);

watch(
    engine,
    (now, _, onCleanup) => {
        if (!now) return;
        const { vault } = now;
        const read = async () => {
            policy.value = await vault.policy();
            swipe.value = (await vault.library.setting<boolean>('swipe')) ?? false;
            wifiOnly.value = policy.value.media_network === 'wifi' || (await vault.wifiOnly());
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
