// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, reactive, shallowRef } from 'vue';
import { version } from '../../../package.json';
import { Device, type Enrolment, type Person, type SyncEngine, type SyncState, type Vault } from '@/device';
import { locale } from '@/lib/i18n/strings';
import { type Obstacle, obstacle } from './start';

// Who uses this device, who is working now, and how sending goes. There is one of each per tab.

export { version };

const people_ = shallowRef<Person[]>([]);
/** Everyone who uses this device. */
export const everyone = computed(() => people_.value);
/** Those who can still open their store, each once: whoever joined again works in the newer one. */
export const people = computed(() => people_.value.filter((p) => !p.leftover && !p.newer));

/** Somebody whose code was accepted and who has not chosen a PIN yet. */
export const unfinished = shallowRef<Enrolment | null>(null);

/**
 * The engine of the person who is working. Null while the app is locked. A module that watches it may
 * arrive after somebody began to work, so such a watch always looks at once.
 */
export const engine = shallowRef<SyncEngine | null>(null);
/** The person whose PIN is asked for, or who is working. */
export const personId = shallowRef('');
export const person = computed(() => people_.value.find((p) => p.id === personId.value) ?? null);
/** How sending goes for that person, also while the app is locked. */
export const sync = shallowRef<SyncState | null>(null);

export const app = reactive<{ state: 'starting' | 'ready' | 'failed'; obstacle: Obstacle | null }>({
    state: 'starting',
    obstacle: null,
});
/** What went wrong at the start, when it was not the browser. */
export const failure = shallowRef<unknown>(null);

let theDevice: Device | undefined;

export function device(): Device {
    if (!theDevice) throw new Error('the app has not started');
    return theDevice;
}

/** The open store of the person who is working. */
export function vault(): Vault {
    if (!engine.value) throw new Error('nobody is working');
    return engine.value.vault;
}

/** Holds the ID of whoever worked last. */
const LAST = 'obhijatra.person';
/** The office has emptied the store of whoever worked last. Nothing else would tell them why. */
export const emptied = shallowRef(false);

/** Opens what is stored here and starts sending. Nobody needs to enter a PIN for that. */
export async function start(): Promise<void> {
    failure.value = null;
    app.obstacle = await obstacle();
    if (app.obstacle) {
        app.state = 'failed';
        return;
    }
    try {
        theDevice ??= new Device({ version, language: () => locale.value });
        theDevice.subscribe(() => void readPeople());
        await readPeople();
        await theDevice.start();
        await readPeople();
        app.state = 'ready';
    } catch (e) {
        failure.value = e;
        app.state = 'failed';
    }
}

/** Reads again who uses this device. */
export async function readPeople(): Promise<void> {
    const [all, open] = await Promise.all([device().people(), device().unfinished()]);
    people_.value = all;
    unfinished.value = open.at(-1) ?? null;
    if (engine.value && !all.some((p) => p.id === engine.value?.vault.person)) leave();
    if (!people.value.some((p) => p.id === personId.value)) {
        const last = localStorage.getItem(LAST);
        emptied.value = last !== null && !people.value.some((p) => p.id === last);
        const next = people.value.find((p) => p.id === last) ?? people.value[0];
        await choose(next?.id ?? '');
    }
}

let undoSync = () => {};

/** Shows how things stand for this person. Their store stays closed until unlock(). */
export async function choose(id: string): Promise<void> {
    if (personId.value === id) return;
    personId.value = id;
    undoSync();
    undoSync = () => {};
    sync.value = null;
    if (!id) return;
    const theirs = await device().engine(id);
    if (personId.value === id) undoSync = theirs.subscribe((s) => (sync.value = s));
}

/** Opens the store of the person who was chosen. Throws a DeviceError, for example 'wrong_pin'. */
export async function unlock(pin: string): Promise<void> {
    const theirs = await device().engine(personId.value);
    await theirs.vault.unlock(pin);
    work(theirs);
}

/** Takes a person and everything of theirs off this device. Throws 'unsent_records'. */
export async function remove(id: string): Promise<void> {
    const last = localStorage.getItem(LAST);
    // Before it happens: whoever looks in the middle would say that the office has emptied the store.
    localStorage.removeItem(LAST);
    try {
        await device().remove(id);
    } catch (e) {
        const still = await device()
            .people()
            .catch(() => []);
        if (last !== null && (last !== id || still.some((p) => p.id === id)))
            localStorage.setItem(LAST, last);
        throw e;
    }
    await readPeople();
}

let undoLock = () => {};

/** From now on the pages are this person's, until the store is locked, here or in another tab. */
export function work(theirs: SyncEngine): void {
    undoLock();
    localStorage.setItem(LAST, theirs.vault.person);
    undoLock = theirs.vault.subscribe((topics) => {
        if (topics.includes('lock') && !theirs.vault.unlocked) leave();
    });
    engine.value = theirs;
    emptied.value = false;
}

function leave(): void {
    undoLock();
    undoLock = () => {};
    engine.value = null;
}

/** Locks in all tabs. An open form saves first. */
export async function lockNow(): Promise<void> {
    await engine.value?.vault.lockEverywhere();
}
