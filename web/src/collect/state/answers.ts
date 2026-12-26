// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormSession, SessionFile } from '@/engine/types';
import type { StoredFile, Vault } from '@/device';
import type { FormSource, OpenedForm } from '@/fill';
import { locale } from '@/lib/i18n/strings';

// Between the form screens and the encrypted store.

/** The files of a record, as the form screens want them. */
export async function filesOf({ files }: Vault, record: string): Promise<SessionFile[]> {
    return (await files.list(record)).map((f) => sessionFile(files, f));
}

const sessionFile = (files: Vault['files'], f: StoredFile): SessionFile => ({
    name: f.name,
    type: f.type,
    size: f.size,
    blob: () => files.blob(f.id),
});

/** One version of a form, with its files. */
export async function sourceOf(
    { library }: Vault,
    version: string,
    lastSaved: string | null = null,
): Promise<FormSource> {
    return {
        xform: await library.xform(version),
        files: (name) => library.attachment(version, name),
        lastSaved,
    };
}

/**
 * Stores the files that a draft has gained, and gives the IDs of those it has lost. They are deleted
 * only once the answers that no longer name them are stored: the app may be closed in between.
 */
export async function storeFiles(
    { files }: Vault,
    record: string,
    wanted: readonly SessionFile[],
): Promise<string[]> {
    const have = new Map((await files.list(record)).map((f) => [f.name.toLowerCase(), f]));
    for (const file of wanted) {
        const old = have.get(file.name.toLowerCase());
        have.delete(file.name.toLowerCase());
        // Every new photo has a name of its own; what is written again under its old name, such as a
        // log, has another size.
        if (old?.size !== file.size) await files.add(record, file.name, file.type, await file.blob());
    }
    return [...have.values()].map((f) => f.id);
}

/** What the form engine keeps in the record about the record itself. */
export function metaOf(xml: string, name: 'instanceID' | 'instanceName'): string {
    const doc = new DOMParser().parseFromString(xml, 'application/xml');
    const [found] = doc.getElementsByTagNameNS('*', name);
    return found?.textContent?.trim() ?? '';
}

/** What to call a record before the form gives it a name: its first answer in words, or "". */
export function firstAnswer(session: FormSession): string {
    for (const { node } of session.outline) {
        if (node.kind !== 'question' || node.type !== 'text' || node.appearance.masked) continue;
        const text = node.value?.trim();
        if (text) return text.length > 80 ? `${text.slice(0, 79)}…` : text;
    }
    return '';
}

/** Under this name the language is kept that a person has chosen for a form. */
export const languageOf = (form: string) => `language|${form}`;

/** Turns a form to the language of the app, for people who have not chosen another for it. */
export function inMyLanguage({ form, session }: OpenedForm): void {
    const mine = form.languages.find((l) => l.tag?.slice(0, 2).toLowerCase() === locale.value);
    if (mine && mine.name !== session.language) session.setLanguage(mine.name);
}
