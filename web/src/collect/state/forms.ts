// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormSummary, Vault } from '@/device';
import { locale } from '@/lib/i18n/strings';

/** The form's name in the language on screen, where it has one. */
export function formName({ item }: Pick<FormSummary, 'item'>): string {
    return item.titles?.[locale.value] || item.name;
}

export interface ProjectForms {
    id: string;
    name: string;
    forms: FormSummary[];
}

/** Forms under the names of their projects. What can be filled in comes before what is ending. */
export function byProject(
    forms: readonly FormSummary[],
    projects: readonly { id: string; name: string }[],
): ProjectForms[] {
    const names = new Map(projects.map((p) => [p.id, p.name]));
    const groups = new Map<string, ProjectForms>();
    for (const form of forms) {
        const id = form.item.project;
        const group = groups.get(id) ?? { id, name: names.get(id) ?? '', forms: [] };
        group.forms.push(form);
        groups.set(id, group);
    }
    const order = (f: FormSummary) => (f.item.state === 'open' ? 0 : 1);
    for (const g of groups.values()) g.forms.sort((a, b) => order(a) - order(b));
    return [...groups.values()].sort((a, b) => a.name.localeCompare(b.name));
}

/** Up to this many rows are seen at a glance; a longer list can be searched. */
export const many = 8;

/** Whether a name holds what somebody typed. Capitals do not matter. */
export const matches = (name: string, search: string): boolean => fold(name).includes(fold(search));
const fold = (text: string) => text.normalize('NFC').toLocaleLowerCase();

/** The names of all forms by their ID, also of those a record on this device was filled in with. */
export async function namesOfForms({ library }: Vault): Promise<Map<string, string>> {
    return new Map((await library.forms()).map((f) => [f.id, formName(f)]));
}
