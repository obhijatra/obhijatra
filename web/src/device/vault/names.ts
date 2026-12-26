// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { lockJson, openJson } from '../crypto/box';
import type { Bytes } from '../crypto/encoding';
import type { FormItem } from '../sync/messages';
import type { Database } from './database';
import type { RegistrySchema } from './schema';

/**
 * The device's own key, for the little that has to be read without a PIN and still says something:
 * the names on the lock screen, which form an unsent record belongs to, and the keys that a person
 * has accepted. It cannot be exported, so a copy of the browser's files is of no use elsewhere.
 */
export async function deviceKey(registry: Database<RegistrySchema>): Promise<CryptoKey> {
    const known = await registry.read(['keys'], (tx) => tx.objectStore('keys').get('names'));
    if (known) return known;
    const usages: KeyUsage[] = ['encrypt', 'decrypt'];
    const fresh = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, usages);
    return registry.write(['keys'], async (tx) => {
        const stored = await tx.objectStore('keys').get('names');
        if (!stored) await tx.objectStore('keys').put(fresh, 'names');
        return stored ?? fresh;
    });
}

/** What makes a version of a form the same one on a server that gives everything new IDs. */
export type FormVersion = Pick<FormItem, 'project' | 'xml_form_id' | 'version'>;

const aboutPackage = 'obhijatra/1|outbox|about';

/** Notes next to a sealed record which form it is of, readable when its store cannot be opened. */
export async function lockForm(registry: Database<RegistrySchema>, form: FormVersion): Promise<Bytes> {
    const { project, xml_form_id, version } = form;
    return lockJson(await deviceKey(registry), aboutPackage, { project, xml_form_id, version });
}

export const openForm = async (registry: Database<RegistrySchema>, box: Bytes): Promise<FormVersion> =>
    openJson(await deviceKey(registry), aboutPackage, box);
