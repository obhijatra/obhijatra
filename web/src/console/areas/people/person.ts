// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ApiError, call } from '@/lib/api/client';
import type { Person, PersonIn } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';

export const fetchPerson = (id: string): Promise<Person> =>
    call('GET /api/v1/people/{person}', { path: { person: id } });

/** Saves part of what is known about a person. The rest stays as `now` has it. */
export function savePerson(now: Person, part: Partial<PersonIn>): Promise<Person> {
    const { id, name, email, language, status, properties, revision } = now;
    return call('PUT /api/v1/people/{person}', {
        path: { person: id },
        body: { name, email, language, status, properties, revision, ...part },
    });
}

/** Adds details that were missing when the page was opened. Somebody may have entered others since. */
export async function addDetails(id: string, added: Record<string, string>): Promise<void> {
    const now = await fetchPerson(id);
    const missing = Object.entries(added).filter(([name, value]) => now.properties[name] !== composed(value));
    if (!missing.length) return;
    if (missing.some(([name]) => now.properties[name] !== undefined))
        throw new ApiError(409, 'changed_meanwhile');
    await savePerson(now, { properties: { ...now.properties, ...added } });
}
