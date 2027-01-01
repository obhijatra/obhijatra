// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * Which question of a form asks for a row of a shared list. Read from the form itself, without the form engine, so that
 * the app can say it for every form on the device.
 */

import { parseAppearance } from './appearance';
import { fileOfSearch, instanceOf } from './itemsets';
import { fileName } from './text';
import { childElements, firstChild, parseXml, XFORMS } from './xml';

/**
 * The path of the first question that asks for one row of the list in a file, such as "villages.csv", or null. The answer
 * has to be the row's ID. A question in a repeat does not count: that form is about several rows.
 */
export function choosesFrom(xform: string, file: string): string | null {
    const doc = parseXml(xform);
    const [model] = doc.getElementsByTagNameNS(XFORMS, 'model');
    const files = new Map(
        (model ? childElements(model, 'instance') : []).map((i) => [
            i.getAttribute('id'),
            fileName(i.getAttribute('src')?.trim() ?? ''),
        ]),
    );
    const isFile = (name: string) => name.toLowerCase() === file.toLowerCase();
    const asks = (select: Element): boolean => {
        const ref = select.getAttribute('ref')?.trim();
        if (!ref || select.closest('repeat')) return false;
        const { search } = parseAppearance(select.getAttribute('appearance') ?? '');
        if (search !== null) {
            const values = childElements(select, 'item').map((i) =>
                firstChild(i, 'value')?.textContent?.trim(),
            );
            return values.includes('name') && isFile(`${fileOfSearch(search, ref) ?? ''}.csv`);
        }
        const set = firstChild(select, 'itemset');
        if (!set || firstChild(set, 'value')?.getAttribute('ref')?.trim() !== 'name') return false;
        const id = instanceOf(set.getAttribute('nodeset') ?? '');
        return id !== null && isFile(files.get(id) ?? '');
    };
    const question = Array.from(doc.getElementsByTagNameNS(XFORMS, 'select1')).find(asks);
    return question?.getAttribute('ref')?.trim() ?? null;
}
