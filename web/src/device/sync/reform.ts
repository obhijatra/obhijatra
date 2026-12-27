// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { each, unlessDamaged } from '../each';
import { DeviceError } from '../errors';
import type { Known } from '../vault/library';
import type { PackageRow } from '../vault/schema';
import type { Vault } from '../vault/vault';
import type { FormItem, ProjectItem } from './messages';
import { packAnew } from './pack';
import { mayPass, notAllowed, unknownForm } from './settle';

// A server that was set up again from a backup may not know a form that this device has records of. It
// refuses them, and they are kept. When the form comes back, it has another ID; its project, name and
// version tell that it is the same (contracts/osp-v1.md, section 2). Nor may such a server know that the
// person had a role in a project; the role is back when the project is.

/** A form as which a record can be sent that the server does not know. */
export interface FormChoice {
    /** The form's ID. */
    form: string;
    name: string;
    version: string;
    project: string;
    /** The name of the project; "" if it is not known. */
    projectName: string;
}

/** Sends records again whose form or whose project has come back. Called at the end of a pull. */
export async function reform(vault: Vault): Promise<void> {
    const packages = await refused(vault);
    if (packages.length === 0) return;
    const forms = await vault.library.all<FormItem>('form');
    const fault = await each(packages, async (p) => {
        // Of one that does not say any more which form it is of, a person has to take care.
        const wanted = await unlessDamaged(vault.openForm(p.about));
        if (!wanted) return;
        if (p.reason === notAllowed) return sendWithRole(vault, p, wanted.project);
        const form = forms.find((f) => f.project === wanted.project && isSame(f, wanted));
        // Once for each version: the server may have a reason that this device does not know.
        if (form && p.triedVersion !== form.version_id) await sendAsForm(vault, p, form);
    });
    if (fault) throw fault;
}

/** Sends a record again if the project of its form is here, as it is once somebody has given a role in it. */
async function sendWithRole(vault: Vault, p: PackageRow, project: string): Promise<void> {
    const item = await vault.db.read(['objects'], (tx) =>
        tx.objectStore('objects').get(['project', project]),
    );
    // Once each time the project comes, for the same reason.
    const triedRole = item ? `${vault.person}|${item.generation}` : '';
    if (triedRole === (p.triedRole ?? '')) return;
    if (item) {
        await packAnew(vault, p, { triedRole });
        vault.changed('records', 'outbox');
        return;
    }
    await vault.db.write(['outbox'], async (tx) => {
        const now = await tx.objectStore('outbox').get(p.id);
        if (now) await tx.objectStore('outbox').put({ ...now, triedRole });
    });
}

/** The forms of this name and version in every project, for a record that the server does not know. */
export async function formChoices(vault: Vault, record: string): Promise<FormChoice[]> {
    const p = (await refused(vault)).find((x) => x.record === record && x.reason === unknownForm);
    if (!p) return [];
    const wanted = await vault.openForm(p.about);
    const [forms, projects] = await Promise.all([
        vault.library.all<FormItem>('form'),
        vault.library.all<ProjectItem>('project'),
    ]);
    return forms
        .filter((f) => isSame(f, wanted))
        .map(({ id, name, version, project }) => ({
            form: id,
            name,
            version,
            project,
            projectName: projects.find((x) => x.id === project)?.name ?? '',
        }));
}

/** Sends a record as one of its choices. */
export async function sendAs(vault: Vault, record: string, form: string): Promise<void> {
    const choices = await formChoices(vault, record);
    const p = (await refused(vault)).find((x) => x.record === record);
    const item = await vault.library.one<FormItem>('form', form);
    if (!p || !item || !choices.some((c) => c.form === form)) throw new DeviceError('not_found');
    await sendAsForm(vault, p, item);
}

const isSame = (f: FormItem, wanted: Pick<FormItem, 'xml_form_id' | 'version'>) =>
    f.xml_form_id === wanted.xml_form_id && f.version === wanted.version;

const refused = async (vault: Vault): Promise<PackageRow[]> =>
    (await vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll())).filter(mayPass);

async function sendAsForm(vault: Vault, p: PackageRow, form: Known<FormItem>): Promise<void> {
    await packAnew(vault, p, {
        form: form.id,
        version: form.version_id,
        about: await vault.lockForm(form),
        triedVersion: form.version_id,
    });
    vault.changed('records', 'outbox');
}
