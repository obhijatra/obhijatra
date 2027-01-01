// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { watch } from 'vue';
import { DeviceError, type Line, type ListItem, type ListView, type Vault } from '@/device';
import { toLatinDigits } from '@/lib/i18n';
import { plain } from '@/lib/search';
import { engine } from './app';

// How somebody looks at a shared list. It can have 50,000 entries, so each step goes through them once, and nothing
// is worked out again that did not change.

/** What a person has chosen for one list. It is kept on the device. */
export interface Look {
    /** Columns beside the name, `mostColumns` at most. */
    columns: string[];
    sort: Sort;
    /** Only entries with this value in this column; an empty value stands for those without one. */
    filter: { column: string; value: string } | null;
    /** The column by which the entries are put into groups, or null. */
    group: string | null;
}
export type Sort = { by: 'name' | 'change' } | { by: 'column'; column: string };

export const mostColumns = 3;
export const firstLook: Look = { columns: [], sort: { by: 'name' }, filter: null, group: null };
export const isFirst = (l: Look): boolean => JSON.stringify(l) === JSON.stringify(firstLook);

const lookOf = (list: string) => `list|${list}`;

/** What was chosen, without columns that the list has lost. */
export async function readLook({ library }: Vault, list: ListItem & { id: string }): Promise<Look> {
    const kept = (await library.setting<Look>(lookOf(list.id))) ?? firstLook;
    const has = (column: string) => list.properties.includes(column);
    return {
        columns: kept.columns.filter(has),
        sort: kept.sort.by === 'column' && !has(kept.sort.column) ? firstLook.sort : kept.sort,
        filter: kept.filter && has(kept.filter.column) ? kept.filter : null,
        group: kept.group !== null && has(kept.group) ? kept.group : null,
    };
}

export const keepLook = ({ library }: Vault, list: string, look: Look): Promise<void> =>
    library.setSetting(lookOf(list), look);

/** A list as its page shows it. */
export async function readList(store: Vault, list: string) {
    const item = await store.library.one<ListItem>('list', list);
    if (!item) throw new DeviceError('not_found');
    const look = await readLook(store, item);
    return store.rows.with(list, async (view) => {
        return { item, look, size: view.size, entries: await entriesOf(view, look) };
    });
}

/** An entry as the page draws it. */
export interface Entry {
    uuid: string;
    label: string;
    at: number;
    /** The values of the columns beside the name. */
    shown: string[];
    /** The value by which it is grouped; empty without groups. */
    group: string;
}

/** The entries that somebody sees who looks at a list in this way, in the order in which they see them. */
export async function entriesOf(view: ListView, look: Look): Promise<Entry[]> {
    const { columns, sort, filter, group } = look;
    const asked = [...columns];
    const at = (column: string | null | undefined): number => {
        if (column === null || column === undefined) return -1;
        if (!asked.includes(column)) asked.push(column);
        return asked.indexOf(column);
    };
    const sortAt = at(sort.by === 'column' ? sort.column : null);
    const filterAt = at(filter?.column);
    const groupAt = at(group);
    // The names are at hand; for anything else the whole list has to be read.
    const lines =
        asked.length === 0 && sort.by === 'name'
            ? view.names().map((n): Line => ({ ...n, at: 0, values: [] }))
            : await view.lines(asked);
    const kept = filter ? lines.filter((l) => l.values[filterAt] === filter.value) : lines;
    return sorted(kept, sort, sortAt).map(({ uuid, label, at, values }) => {
        return { uuid, label, at, shown: values.slice(0, columns.length), group: values[groupAt] ?? '' };
    });
}

/** Finds those that hold what somebody typed: in their name, in a column that shows, or in the name of their group. */
export function finder(entries: Entry[], columns: number): (search: string) => Entry[] {
    let texts: string[] | undefined;
    return (search) => {
        const wanted = plain(search.trim());
        if (!wanted) return entries;
        texts ??= entries.map((e) => plain([e.label, ...e.shown.slice(0, columns), e.group].join('\n')));
        return entries.filter((_, i) => texts![i]!.includes(wanted));
    };
}

/** Entries with the same place stay in the order of the list. */
function sorted(lines: readonly Line[], sort: Sort, column: number): readonly Line[] {
    if (sort.by === 'name') return lines;
    if (sort.by === 'change') return [...lines].sort((a, b) => b.at - a.at);
    const keyed = lines.map((line) => ({ line, key: keyOf(line.values[column]!) }));
    return keyed.sort((a, b) => compare(a.key, b.key)).map(({ line }) => line);
}

/** A value as something to sort by: numbers by their size, whichever digits they have. */
interface Key {
    number: number | null;
    text: string;
}

function keyOf(value: string): Key {
    const text = plain(value.trim());
    const digits = toLatinDigits(text);
    return { number: /^[-+]?\d+(\.\d+)?$/.test(digits) ? Number(digits) : null, text };
}

/** Numbers come first, then words, and last what is empty. */
function compare(a: Key, b: Key): number {
    const kind = (k: Key) => (k.number !== null ? 0 : k.text ? 1 : 2);
    if (kind(a) !== kind(b)) return kind(a) - kind(b);
    if (a.number !== null && b.number !== null && a.number !== b.number) return a.number - b.number;
    return a.text < b.text ? -1 : a.text > b.text ? 1 : 0;
}

/** A value of a column with the number of entries that have it. */
export interface Value {
    value: string;
    n: number;
}

/** The values of a column, in the order in which entries are sorted by it. */
export function valuesIn(values: Iterable<string>): Value[] {
    const counts = new Map<string, number>();
    for (const v of values) counts.set(v, (counts.get(v) ?? 0) + 1);
    const all = [...counts].map(([value, n]) => ({ value, n, key: keyOf(value) }));
    return all.sort((a, b) => compare(a.key, b.key)).map(({ value, n }) => ({ value, n }));
}

/** One line of the page: an entry, or the head of a group. */
export type Item =
    { kind: 'entry'; id: string; entry: Entry } | { kind: 'group'; id: string; group: Value; open: boolean };

/** What the page draws. Groups are closed unless somebody has opened them. */
export function itemsOf(entries: Entry[], group: string | null, isOpen: (value: string) => boolean): Item[] {
    const item = (entry: Entry): Item => ({ kind: 'entry', id: entry.uuid, entry });
    if (group === null) return entries.map(item);
    const members = new Map<string, Entry[]>();
    for (const e of entries) {
        const of = members.get(e.group);
        if (of) of.push(e);
        else members.set(e.group, [e]);
    }
    return valuesIn(entries.map((e) => e.group)).flatMap((g): Item[] => {
        const open = isOpen(g.value);
        const head: Item = { kind: 'group', id: `group ${g.value}`, group: g, open };
        return open ? [head, ...members.get(g.value)!.map(item)] : [head];
    });
}

/** Where somebody was in a list, for when they come back from one of its entries. */
export interface Place {
    search: string;
    /** The groups that are open. */
    open: string[];
    /** The line at the top of the screen, and how far from the edge it stood. */
    at: { id: string; top: number } | null;
}

/** It may hold what somebody looked for, so it is gone before the next person opens their store. */
export const places = new Map<string, Place>();
watch(engine, () => places.clear(), { flush: 'sync' });
