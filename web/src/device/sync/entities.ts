// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { childElements, firstChild, parseXml } from '@/engine/xml';

const ENTITIES = 'http://www.opendatakit.org/xforms/entities';

/** What a record does to one row of a shared list. */
export interface EntityChange {
    /** The name of the list. */
    list: string;
    /** The ID of the row, as other forms will know it. */
    row: string;
    create: boolean;
    update: boolean;
    label: string;
    values: Record<string, string>;
    /** Which row the form showed: its __version; 0 for a row that the record makes. */
    base: number;
    /** Its __trunkVersion, 0 when that was empty. Left out by forms that do not know of it. */
    trunk?: number;
    /** Its __branchId, or "". */
    branch: string;
}

/** A part of a form that describes one row: the whole form, a group or a repeat. */
interface Rule {
    at: string[];
    /** What a record may do at all. Whether it does is for the record to say: a form can make it depend on answers. */
    create: boolean;
    update: boolean;
    /** Where each property comes from, seen from there. */
    from: { property: string; path: string[] }[];
}

/**
 * Reads from a finished record what it does to shared lists. The record says which row it is about,
 * and the form says which answers become which properties, as the ODK entities specification has it.
 */
export function readEntities(xform: string, record: string): EntityChange[] {
    if (!xform.includes(ENTITIES)) return [];
    const root = parseXml(record).documentElement;
    return rulesOf(xform).flatMap((rule) =>
        find([root], rule.at.slice(1)).flatMap((part) => changeOf(part, rule) ?? []),
    );
}

function rulesOf(xform: string): Rule[] {
    const head = firstChild(parseXml(xform).documentElement, 'head');
    const model = head && firstChild(head, 'model');
    const root = model && firstChild(model, 'instance')?.firstElementChild;
    if (!root) return [];
    const rules = new Map<string, Rule>();
    const look = (e: Element, at: string[]) => {
        // A repeat stands in the form twice: as an example and as its first entry.
        const entity = entityOf(e);
        const [create, update] = [!!entity?.hasAttribute('create'), !!entity?.hasAttribute('update')];
        if (entity) rules.set(at.join('/'), { at, create, update, from: [] });
        for (const child of childElements(e)) look(child, [...at, child.localName]);
    };
    look(root, [root.localName]);

    for (const bind of childElements(model, 'bind')) {
        const property = bind.getAttributeNS(ENTITIES, 'saveto');
        const path = bind.getAttribute('nodeset')?.trim().split('/').slice(1) ?? [];
        if (!property) continue;
        // The answer belongs to the nearest part around it that describes a row.
        let depth = path.length - 1;
        while (depth > 0 && !rules.has(path.slice(0, depth).join('/'))) depth--;
        rules.get(path.slice(0, depth).join('/'))?.from.push({ property, path: path.slice(depth) });
    }
    return [...rules.values()];
}

function changeOf(part: Element, rule: Rule): EntityChange | null {
    const entity = entityOf(part);
    const list = entity?.getAttribute('dataset');
    const row = rowId(entity?.getAttribute('id') ?? '');
    if (!entity || !list || !row) return null;
    const create = rule.create && isTrue(entity, 'create');
    const update = rule.update && isTrue(entity, 'update');
    if (!create && !update) return null;
    const values: Record<string, string> = {};
    for (const { property, path } of rule.from) {
        // An empty answer empties the property; one that does not count for this record is not there.
        const answer = find([part], path)[0];
        if (answer) values[property] = answer.textContent;
    }
    const trunk = entity.getAttribute('trunkVersion');
    return {
        list,
        row,
        create,
        update,
        label: textOf(firstChild(entity, 'label')),
        values,
        base: update ? versionOf(entity.getAttribute('baseVersion')) : 0,
        ...(update && trunk !== null && { trunk: versionOf(trunk) }),
        branch: (entity.getAttribute('branchId') ?? '').trim(),
    };
}

const versionOf = (text: string | null): number => (/^\s*\d{1,15}\s*$/.test(text ?? '') ? Number(text) : 0);

const entityOf = (e: Element): Element | null => {
    const meta = firstChild(e, 'meta');
    return meta && firstChild(meta, 'entity');
};

const textOf = (e: Element | null) => (e?.textContent ?? '').trim();

const isTrue = (e: Element, name: string) => ['1', 'true'].includes((e.getAttribute(name) ?? '').trim());

const find = (from: Element[], path: string[]): Element[] =>
    path.reduce((found, name) => found.flatMap((e) => childElements(e, name)), from);

/** Forms may write "uuid:" in front of an ID and use capitals; the server keeps neither. */
const rowId = (id: string) =>
    id
        .trim()
        .toLowerCase()
        .replace(/^uuid:/, '');
