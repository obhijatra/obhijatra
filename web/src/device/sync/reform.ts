// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { DeviceError } from '../errors';
import type { Known } from '../vault/library';
import type { PackageRow } from '../vault/schema';
import type { Vault } from '../vault/vault';
import { isLost } from './adopt';
import type { FormItem, ProjectItem } from './messages';
import { packAnew } from './pack';

// A server that was set up again from a backup may not know a form that this device has records of. It
// refuses them, and they are kept. When the form comes back, it has another ID; its project, name and
// version tell that it is the same (contracts/osp-v1.md, section 2).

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

/** Sends records again whose form has come back in the same project. Called at the end of a pull. */
export async function reform(vault: Vault): Promise<void> {
    const packages = await refused(vault);
    if (packages.length === 0) return;
    const forms = await vault.library.all<FormItem>('form');
    for (const p of packages) {
        const wanted = await vault.openForm(p.about);
        const form = forms.find((f) => f.project === wanted.project && isSame(f, wanted));
        // Once for each version: the server may have a reason that this device does not know.
        if (form && p.triedVersion !== form.version_id) await sendAsForm(vault, p, form);
    }
}

/** The forms of this name and version in every project, for a record that the server does not know. */
export async function formChoices(vault: Vault, record: string): Promise<FormChoice[]> {
    const p = (await refused(vault)).find((x) => x.record === record);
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
    (await vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll())).filter(isLost);

async function sendAsForm(vault: Vault, p: PackageRow, form: Known<FormItem>): Promise<void> {
    await packAnew(vault, p, {
        form: form.id,
        version: form.version_id,
        about: await vault.lockForm(form),
        triedVersion: form.version_id,
    });
    vault.changed('records', 'outbox');
}
