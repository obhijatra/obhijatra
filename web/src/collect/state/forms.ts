// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormSummary, SyncState, Vault } from '@/device';
import { toLocalDigits } from '@/lib/i18n/format';
import { locale } from '@/lib/i18n/strings';
import { t } from '../words';
import { comingNote } from './progress';

/** The form's name in the language on screen, where it has one. */
export function formName({ item }: Pick<FormSummary, 'item'>): string {
    return item.titles?.[locale.value] || item.name;
}

/** What stands under the form's name: why nothing can be begun with it, or which version it is. */
export function formNote(form: FormSummary, sync: SyncState | null): string {
    const coming = sync ? comingNote(form, sync) : '';
    if (!form.ready) return coming;
    if (form.item.state === 'closing') return t('form_closing');
    if (form.sealingQuestion === 'first') return t('form_keys_first');
    if (form.sealingQuestion === 'none_left') return t('form_keys_none');
    const version = t('form_version', { version: toLocalDigits(form.item.version || '1') });
    const sealed = form.sealing.mode === 'e2ee' ? t('form_e2ee') : '';
    return [version, coming, sealed].filter(Boolean).join(' · ');
}

/** Where pressing a form leads: nowhere while nothing can be begun with it. `about` is a row to begin with. */
export function pageOf(
    { id, ready, item, sealing, sealingQuestion }: FormSummary,
    about = '',
): { to?: string } {
    if (ready === null || item.state !== 'open') return {};
    if (sealingQuestion === 'first') return { to: `/keys/${id}${about}` };
    return sealingQuestion === 'none_left' && !sealing.keys.length ? {} : { to: `/fill/new/${id}${about}` };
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

/** The names of all forms by their ID, also of those a record on this device was filled in with. */
export async function namesOfForms({ library }: Vault): Promise<Map<string, string>> {
    return new Map((await library.forms()).map((f) => [f.id, formName(f)]));
}
