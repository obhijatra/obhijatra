// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormSummary, ListItem, Row, Vault } from '@/device';
import { choosesFrom } from '@/engine/chooses';
import type { FormSession } from '@/engine/types';

// Work that starts from an entry of a shared list: which forms go with it, and how one of them begins with it
// (docs/decisions/0021-work-from-a-row.md).

/** The questions that were looked for, by version of a form and file. What stands in a version never changes. */
const found = new Map<string, string | null>();

/** The path of the question with which a version of a form asks for an entry of a list, or null. */
export async function questionFor({ library }: Vault, version: string, list: string): Promise<string | null> {
    const files = (await library.version(version))?.attachments.filter((a) => a.list === list) ?? [];
    for (const { name } of files) {
        const key = JSON.stringify([version, name]);
        if (!found.has(key)) found.set(key, lookFor(await library.xform(version), name));
        const question = found.get(key);
        if (question) return question;
    }
    return null;
}

function lookFor(xform: string, file: string): string | null {
    try {
        return choosesFrom(xform, file);
    } catch {
        // It cannot be filled in either, and says why when somebody tries.
        return null;
    }
}

/** With this column a list says for each entry which forms go with it, by their form IDs with spaces between them. */
const formsColumn = 'forms';

/**
 * Whether several values with spaces between them hold this one. It can have spaces of its own, as on the server
 * (severalIn in store/lists.go).
 */
function among(several: string, one: string): boolean {
    const spaced = (text: string) => ` ${text.trim().replace(/\s+/g, ' ')} `;
    return spaced(several).includes(spaced(one));
}

/** The forms on this device that ask for an entry of this list and with which a record can be begun. */
export async function formsFor(
    vault: Vault,
    list: ListItem & { id: string },
    row: Pick<Row, 'data'>,
): Promise<FormSummary[]> {
    const named = list.properties.includes(formsColumn) ? (row.data[formsColumn] ?? '') : undefined;
    const out: FormSummary[] = [];
    for (const form of await vault.library.forms()) {
        const { item, ready } = form;
        if (!ready || item.state !== 'open' || item.project !== list.project) continue;
        if (named !== undefined && !among(named, item.xml_form_id)) continue;
        if (await questionFor(vault, ready, list.id)) out.push(form);
    }
    return out;
}

/** Answers the question at a path with an entry. False when the question does not offer it, or is not there. */
export function choose(session: FormSession, path: string, row: string): boolean {
    const question = session.find(path);
    if (question?.kind !== 'question' || question.type !== 'select_one' || question.readonly) return false;
    if (!question.choices.some((c) => c.value === row)) return false;
    question.setValue(row);
    return true;
}
