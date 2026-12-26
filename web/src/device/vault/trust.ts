// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { lockJson, openJson } from '../crypto/box';
import { sha256 } from '../crypto/hash';
import { type Env, exclusively } from '../env';
import { type FormItem, recipientsOf } from '../sync/messages';
import type { Database } from './database';
import { deviceKey } from './names';
import { type PersonRow, type RegistrySchema, isSamePerson, under } from './schema';

// For an end-to-end encrypted form the person decides which keys to trust, not the server: a server
// that somebody has taken over could name a key of its own (contracts/osp-v1.md, "form"). What was
// accepted is kept for the account, outside of its store, so that it outlasts the form's deletion, a
// new ID of the form, and the store itself.

/** What makes a form the same form, whatever ID the server gives it. */
export type FormName = Pick<FormItem, 'project' | 'xml_form_id'>;

export type Question = '' | 'first' | 'keys' | 'opened' | 'none_left';

export interface Decision {
    /** The keys that records are sealed for now; null as long as the server's own keys do. */
    accepted: string[] | null;
    question: Question;
}

/** What the person has to be asked, now that the server names these keys. */
export function decide(accepted: string[] | null, now: FormItem['encryption']): Decision {
    const named = recipientsOf(now);
    if (!accepted) {
        if (now.mode !== 'e2ee') return { accepted, question: '' };
        return { accepted, question: named.length > 0 ? 'first' : 'none_left' };
    }
    if (now.mode === 'sealed') return { accepted, question: 'opened' };
    // A later version of the server may know more ways than this app does.
    if (now.mode !== 'e2ee') return { accepted, question: '' };
    const left = accepted.filter((r) => named.includes(r));
    const question = named.some((r) => !accepted.includes(r)) ? 'keys' : left.length > 0 ? '' : 'none_left';
    // A key that is taken away gives nobody more than they had.
    return { accepted: left.length > 0 ? left : accepted, question };
}

export class Trust {
    constructor(
        private readonly env: Env,
        private readonly registry: Database<RegistrySchema>,
        private readonly me: () => Promise<PersonRow>,
    ) {}

    async accepted(form: FormName): Promise<string[] | null> {
        const key = await this.key(form);
        const row = await this.registry.read(['accepted'], (tx) => tx.objectStore('accepted').get(key));
        return row ? openJson<string[]>(await deviceKey(this.registry), placeOf(key), row.box) : null;
    }

    /** The person trusts these keys, or with null the server itself. */
    accept(form: FormName, keys: string[] | null): Promise<void> {
        return this.alone(() => this.store(form, keys));
    }

    /** Forgets a key that the server has taken away. If it ever comes back, it is a new one. */
    async noteTaken(form: FormItem): Promise<void> {
        await this.alone(async () => {
            const old = await this.accepted(form);
            const { accepted } = decide(old, form.encryption);
            if (accepted && accepted.length !== old?.length) await this.store(form, accepted);
        });
    }

    /** Takes over what the same person accepted under another account. What is known here stays. */
    async takeOver(from: PersonRow): Promise<void> {
        await this.alone(async () => {
            const me = await this.me();
            const all = await this.registry.read(['accepted'], (tx) =>
                tx.objectStore('accepted').getAll(under(from.site, from.account)),
            );
            const key = await deviceKey(this.registry);
            for (const old of all) {
                const keys = await openJson(key, placeOf([old.site, old.account, old.form]), old.box);
                const row = { ...old, site: me.site, account: me.account };
                const at: Key = [row.site, row.account, row.form];
                const box = await lockJson(key, placeOf(at), keys);
                await this.registry.write(['accepted'], async (tx) => {
                    const known = await tx.objectStore('accepted').getKey(at);
                    if (!known) await tx.objectStore('accepted').put({ ...row, box });
                });
            }
        });
    }

    private async store(form: FormName, keys: string[] | null): Promise<void> {
        const key = await this.key(form);
        const [site, account, name] = key;
        const box = keys && (await lockJson(await deviceKey(this.registry), placeOf(key), keys));
        await this.registry.write(['accepted'], async (tx) => {
            if (box) await tx.objectStore('accepted').put({ site, account, form: name, box });
            else await tx.objectStore('accepted').delete(key);
        });
    }

    private async key({ project, xml_form_id }: FormName): Promise<Key> {
        const { site, account } = await this.me();
        return [site, account, await sha256(`${project}|${xml_form_id}`)];
    }

    private alone<T>(work: () => Promise<T>): Promise<T> {
        return exclusively(this.env.locks, 'obhijatra-accepted', work);
    }
}

type Key = [site: string, account: string, form: string];

const placeOf = (key: Key) => `obhijatra/1|accepted|${key.join('|')}`;

/** Forgets what a person accepted, once no store of their account is left on this device. */
export async function forgetTrust(registry: Database<RegistrySchema>, person: PersonRow): Promise<void> {
    await registry.write(['people', 'accepted'], async (tx) => {
        const all = await tx.objectStore('people').getAll();
        const other = all.some((r) => r.id !== person.id && r.wrapping && isSamePerson(r, person));
        if (!other) await tx.objectStore('accepted').delete(under(person.site, person.account));
    });
}
