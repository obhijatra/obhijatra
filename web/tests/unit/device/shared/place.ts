// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What the tests of the store need from their surroundings: Node brings a made-up world, a browser
// brings itself with a clock that can be set.
import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { deleteDB } from 'idb';
import { newSigningKey } from '@/device/crypto/jws';
import type { Env } from '@/device/env';
import { chooseCost, newDataKey, newFactor, normalisePin, wrapDataKey } from '@/device/vault/pin';
import { type PersonRow, openRegistry } from '@/device/vault/schema';
import type { FormItem, ListItem } from '@/device/sync/messages';
import { Vault } from '@/device/vault/vault';

export interface Place {
    /** The surroundings of one tab; every call is another tab. */
    tab(): Env;
    /** Sets the clock forward, or back. */
    forward(ms: number): void;
}

let make: () => Promise<Place>;

export function placesFrom(fn: () => Promise<Place>): void {
    make = fn;
}

export const goodPin = '482915';

/** A PIN check that takes no time. */
export const cheap = { memory: 64, passes: 1, lanes: 1 };

/** Grows with every person. */
let enrolments = 0;

export async function newStore(o: { slowPin?: boolean } = {}) {
    const place = await make();
    await deleteDB('obhijatra');
    const registry = openRegistry();
    const recipient = await identityToRecipient(await generateHybridIdentity());
    const cost = o.slowPin ? await chooseCost() : cheap;

    const addPerson = async (name = 'person-1') => {
        const id = `${name}-${crypto.randomUUID()}`;
        const factor = await newFactor();
        const site = await newSigningKey();
        const row: PersonRow = {
            id,
            site: 'site-1',
            url: 'https://survey.example.org',
            firstUrl: '',
            announced: '',
            siteKeys: [{ jwk: site.jwk, kid: site.kid }],
            laterKeys: [],
            seal: [recipient],
            siteIat: 0,
            device: 'device-1',
            account: 'account-1',
            names: new Uint8Array(0),
            requestKey: await newSigningKey(),
            recordKey: await newSigningKey(),
            factor,
            wrapping: await wrapDataKey(await newDataKey(), id, normalisePin(goodPin), factor, cost),
            wrongPins: 0,
            lastWrongAt: 0,
            pinRun: 0,
            refused: '',
            lastPull: 0,
            heir: '',
            strangers: [],
            order: ++enrolments,
            createdAt: place.tab().now(),
        };
        await registry.write(['people'], (tx) => tx.objectStore('people').add(row));
        return id;
    };

    const person = await addPerson();
    /** Opens the store as another tab, or the same tab after a reload, would. */
    const open = async (who = person) => new Vault(who, place.tab(), openRegistry(), '0.1.0');
    const vault = await open();
    await vault.unlock(goodPin);
    return { place, registry, person, vault, open, addPerson };
}

export type Store = Awaited<ReturnType<typeof newStore>>;

export const aForm: FormItem = {
    project: 'project-1',
    xml_form_id: 'household',
    name: 'Household visit',
    titles: {},
    version_id: 'version-1',
    version: '1',
    state: 'open',
    xform: { sha256: 'a'.repeat(64), size: 0 },
    attachments: [],
    encryption: { mode: 'sealed' },
    settings: { auto_send: true, keep_sent_days: 30, allow_edit_sent: false },
};

export const aList: ListItem = {
    project: 'project-1',
    name: 'people',
    title: 'People',
    properties: ['age', 'village'],
};

/** Stores a form as a pull does. */
export async function addForm(v: Vault, id = 'form-1', item: FormItem = aForm): Promise<void> {
    const object = await v.library.prepare('form', id, 1, item);
    const version = await v.library.prepareVersion(id, item, 1);
    await v.db.write(['objects', 'versions'], async (tx) => {
        await tx.objectStore('objects').put(object);
        await tx.objectStore('versions').put(version);
    });
}

export const newDraft = (v: Vault, more: Partial<Parameters<Vault['records']['create']>[0]> = {}) =>
    v.records.create({
        form: 'form-1',
        version: 'version-1',
        instance: `uuid:${crypto.randomUUID()}`,
        xml: '<data><name>Rahima</name></data>',
        title: 'Rahima',
        ...more,
    });
