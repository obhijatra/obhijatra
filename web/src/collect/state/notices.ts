// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, ref, watch } from 'vue';
import { type StorageState, storageState } from '@/device';
import { formatBytes, formatDate } from '@/lib/i18n';
import type { Tone } from '@/ui/states';
import { type CollectKey, t } from '../words';
import { engine, everyone, sync } from './app';
import { now } from './clock';
import { earlier } from './earlier';
import { inPrivate, install, platform } from './platform';
import { policy } from './settings';
import { applyUpdate, update } from './update';

// What the person should know before they go on. Each says what is wrong and what to do; the most
// pressing one is first.

export interface Notice {
    id: string;
    tone: Tone;
    heading: string;
    text: string;
    /** A page that helps, or something to do. */
    action?: { label: string; to?: string; href?: string; run?: () => Promise<unknown> };
    /** The person may put it away; it comes back at the next start. */
    closable?: boolean;
}

export const storage = ref<StorageState | null>(null);
export async function readStorage(): Promise<void> {
    storage.value = await storageState();
}

/** Less room than this, and the next few photos may not fit. */
const littleRoom = 150_000_000;
const day = 86_400_000;

const pinShort = ref(false);
watch(
    engine,
    (now, _, onCleanup) => {
        pinShort.value = false;
        void readStorage();
        if (!now) return;
        const look = () =>
            void now.vault.pinTooShort().then(
                (yes) => (pinShort.value = yes),
                () => {},
            );
        look();
        onCleanup(now.vault.subscribe((topics) => topics.includes('settings') && look()));
    },
    { immediate: true },
);

const put = ref(new Set<string>());
export const putAway = (id: string): void => void put.value.add(id);

/** Days left before the store stays closed until the server has been reached; null while far off. */
export function daysLeft(lastContact: number, mostDays: number, at: number): number | null {
    // Nought means that the organisation sets no limit.
    if (lastContact === 0 || mostDays === 0) return null;
    const left = Math.ceil((lastContact + mostDays * day - at) / day);
    // A fifth of the time, but not less than a day's notice.
    return left <= Math.max(1, Math.round(mostDays / 5)) ? Math.max(0, left) : null;
}

const plain = (id: CollectKey, tone: Tone, more: Partial<Notice> = {}): Notice => ({
    id,
    tone,
    heading: t(id),
    text: t(`${id}_text` as CollectKey),
    ...more,
});

export const notices = computed((): Notice[] => {
    const out: Notice[] = [];
    const s = sync.value;
    if (s?.refused) {
        out.push(
            plain(`refused_${s.refused}` as CollectKey, 'error', {
                action: { label: t('enter_code'), to: '/join' },
            }),
        );
    }
    if (s?.movedTo) {
        const done = s.unsent === 0 && s.drafts === 0;
        out.push({
            id: 'moved',
            tone: 'warning',
            heading: t('moved'),
            text: t(done ? 'moved_ready_text' : 'moved_text', { address: s.movedTo }),
            ...(done && { action: { label: t('elsewhere_open'), href: `${s.movedTo}/collect/` } }),
        });
    }
    if (s?.clockSkewMs != null) out.push(plain('clock_wrong', 'warning'));
    if (s?.updateNeeded) {
        out.push(
            plain('update_needed', 'warning', {
                ...(update.ready && { action: { label: t('update_now'), run: applyUpdate } }),
            }),
        );
    } else if (update.ready) {
        out.push(
            plain('update_ready', 'info', {
                action: { label: t('update_now'), run: applyUpdate },
                closable: true,
            }),
        );
    }
    if (update.done) out.push(plain('updated', 'success', { closable: true }));
    if (s?.keysChanged[0]) {
        out.push(
            plain('keys_changed', 'warning', {
                action: { label: t('keys_compare'), to: `/keys/${s.keysChanged[0]}` },
            }),
        );
    }
    const left = s && policy.value && daysLeft(s.lastContact, policy.value.max_offline_days, now.value);
    if (s && policy.value && left !== null && !s.refused) {
        const last = s.lastContact + policy.value.max_offline_days * day;
        out.push({
            id: 'offline_long',
            tone: 'warning',
            heading: t('offline_long'),
            text: t('offline_long_text', { date: formatDate(last) }),
        });
    }
    if (pinShort.value) {
        const least = policy.value?.pin_min ?? 6;
        out.push({
            id: 'pin_short',
            tone: 'warning',
            heading: t('pin_short'),
            text: t('pin_short_text', { n: least }),
            action: { label: t('pin_change'), to: '/pin' },
        });
    }
    const free = storage.value?.free;
    if (free !== undefined && free < littleRoom) {
        out.push({
            id: 'little_room',
            tone: 'warning',
            heading: t('little_room'),
            text: t('little_room_text', { size: formatBytes(free) }),
        });
    }
    if (inPrivate.value) out.push(plain('private_window', 'warning'));
    else if (storage.value?.risk === 'seven_days') {
        out.push(
            plain('seven_days', 'warning', { action: { label: t('install_how'), to: '/settings#install' } }),
        );
    } else if (storage.value?.risk === 'may_be_cleared' && platform !== 'computer') {
        out.push(
            plain('may_be_cleared', 'info', {
                action: install.value
                    ? { label: t('install'), run: install.value }
                    : { label: t('install_how'), to: '/settings#install' },
                closable: true,
            }),
        );
    }
    if (earlier.value.some((e) => !e.agreed)) {
        out.push(plain('earlier', 'info', { action: { label: t('earlier_look'), to: '/earlier' } }));
    }
    if (everyone.value.some((p) => p.leftover)) out.push(plain('leftover', 'info', { closable: true }));
    return out.filter((n) => !n.closable || !put.value.has(n.id));
});
