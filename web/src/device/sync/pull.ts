// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { DeviceError, ifRoom, isCode } from '../errors';
import { type Topic, getMeta, putMeta } from '../vault/context';
import type { PulledRow } from '../vault/rows';
import type { ObjectRow, PullState, Rules, VersionRow } from '../vault/schema';
import { ensureRoom, forNotes } from '../vault/storage';
import type { Vault } from '../vault/vault';
import type { Client } from './client';
import { type Order, noteWipe } from './commands';
import { type CommandItem, type FormItem, type Page, type PageItem, readPolicy } from './messages';
import { believePage } from './proof';
import { forgetOldKey, learnSite } from './site';

/** A page may be this large; 1000 rows of a list are far below. */
const largestPage = 64 << 20;
const fewestItems = 100;
const mostItems = 1000;

export interface PullContext {
    vault: Vault;
    client: Client;
    /** Told whenever something new has been stored. */
    progress(): void;
    stopped(): boolean;
}

const start: PullState = {
    cursor: '',
    generation: 0,
    resetting: false,
    whole: false,
    number: 0,
    open: false,
    wholeIn: 0,
    nextBlock: 1,
};

/** Kinds that are kept as they came. Others, from a newer server, are passed over. */
const kept = ['site', 'account', 'project', 'form', 'list', 'submission', 'message'];

const topics: Record<string, Topic> = {
    entity: 'rows',
    list: 'rows',
    message: 'messages',
    site: 'settings',
    account: 'settings',
    submission: 'records',
};

/**
 * Fetches everything that changed. Needs the open store. Returns the orders of the last page, or null
 * when it was stopped before the end.
 */
export async function pull(c: PullContext): Promise<Order[] | null> {
    let limit = fewestItems;
    await begin(c.vault);
    while (!c.stopped()) {
        const state = await readState(c.vault);
        let fetched: Fetched;
        try {
            fetched = await fetchPage(c, state.cursor, limit);
        } catch (e) {
            // A smaller page has a better chance on a bad connection.
            if (!isCode(e, 'no_connection') || limit === fewestItems) throw e;
            limit = fewestItems;
            continue;
        }
        const { page, size } = fetched;
        const orders = ordersOf(fetched);
        if (await noteWipe(c.vault, orders)) return orders;
        if (page.items.length > orders.length) await ensureRoom(size, forNotes);
        if (!(await apply(c.vault, state, page))) {
            await begin(c.vault);
            continue;
        }
        if (page.items.length > orders.length) c.progress();
        if (!page.more) return orders;
        limit = Math.min(mostItems, limit * 2);
    }
    return null;
}

/**
 * Looks for orders while news cannot be stored: the store is locked, or full. So a lost phone obeys as
 * well. They are on every page, so one page is enough. Nothing else of it is used; it is fetched again.
 */
export async function lookForOrders(c: PullContext): Promise<Order[]> {
    const orders = ordersOf(await fetchPage(c, (await readState(c.vault)).cursor, 1));
    await noteWipe(c.vault, orders);
    await ifRoom(c.vault.heard());
    return orders;
}

interface Fetched {
    page: Page;
    /** Its size in bytes. */
    size: number;
    /** When this device asked for it, by its own clock. */
    askedAt: number;
}

const ordersOf = ({ page, askedAt }: Fetched): Order[] =>
    page.items
        .filter((i) => i.kind === 'command' && i.op === 'put')
        .map(({ id, data }) => ({
            id,
            data: data as unknown as CommandItem,
            ahead: askedAt - page.time,
        }));

/** Counts the pulls, so that a receipt can be told to have come before one. */
async function begin(vault: Vault): Promise<void> {
    await vault.db.write(['meta'], async (tx) => {
        const now = (await getMeta(tx.objectStore('meta'), 'pull')) ?? start;
        if (now.open) return;
        await putMeta(tx.objectStore('meta'), 'pull', { ...now, number: now.number + 1, open: true });
    });
}

async function readState(vault: Vault): Promise<PullState> {
    return (await vault.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'pull'))) ?? start;
}

/** Fetches one page and checks that the site made exactly this page for this request. */
async function fetchPage({ vault, client }: PullContext, cursor: string, limit: number): Promise<Fetched> {
    const askedAt = vault.env.now();
    const query = cursor ? `cursor=${encodeURIComponent(cursor)}&limit=${limit}` : `limit=${limit}`;
    const answer = await client.send({ method: 'GET', path: `/osp/v1/pull?${query}` });
    const body = await answer.bytes(largestPage);
    const person = await vault.personRow();
    const header = answer.headers.get('Obhijatra-Page') ?? '';
    const { page, signedBy } = await believePage(person, answer.j, header, body);
    // Without progress this would go on for ever.
    if (page.more && page.cursor === cursor) throw new DeviceError('bad_page');
    if (person.siteKeys.length > 1) await forgetOldKey(vault, signedBy);
    return { page, size: body.length, askedAt };
}

/**
 * Stores a page and the new cursor in one transaction. False if the pull was made to start again
 * meanwhile, so that this page is of no use.
 */
async function apply(vault: Vault, state: PullState, page: Page): Promise<boolean> {
    // Everything a complete state mentions gets its number; what has an older one is removed at its
    // end. When one begins again before it ended, what was mentioned so far has an older one too.
    const generation = page.reset ? state.generation + 1 : state.generation;
    const resetting = page.reset || state.resetting;
    const ends = resetting && !page.more;

    const put = page.items.filter((i) => i.op === 'put');
    const gone = page.items.filter((i) => i.op === 'delete');
    const goneRows = idsOf(gone, 'entity');
    const { rows, library } = vault;
    const blocks = await rows.prepare(state.nextBlock, generation, rowsByList(put), goneRows);
    let next = blocks.next;
    const objects: ObjectRow[] = [];
    const versions: VersionRow[] = [];
    let rules: Rules | undefined;
    for (const item of put) {
        if (!kept.includes(item.kind)) continue;
        objects.push(await library.prepare(item.kind, item.id, generation, item.data));
        if (item.kind === 'site') {
            await learnSite(vault, item.data.descriptor as string);
            const policy = readPolicy(item.data.policy);
            rules = {
                wifiOnly: policy.media_network === 'wifi',
                maxOfflineDays: policy.max_offline_days,
            };
        }
        if (item.kind !== 'form') continue;
        const form = item.data as unknown as FormItem;
        versions.push(await library.prepareVersion(item.id, form, next++));
        await library.trust.noteTaken(form);
    }

    const stores = ['meta', 'objects', 'versions', 'blocks', 'blockBodies'] as const;
    const stored = await vault.db.write([...stores], async (tx) => {
        const meta = tx.objectStore('meta');
        const now = (await getMeta(meta, 'pull')) ?? start;
        if (now.cursor !== state.cursor || now.nextBlock !== state.nextBlock) return false;
        for (const row of objects) {
            const old = await tx.objectStore('objects').get([row.kind, row.id]);
            await tx.objectStore('objects').put({ ...row, read: old?.read ?? false });
        }
        for (const row of versions) await tx.objectStore('versions').put(row);
        await rows.put(tx, blocks);
        for (const item of gone) {
            await tx.objectStore('objects').delete([item.kind, item.id]);
            if (item.kind === 'list') await rows.drop(tx, { list: item.id });
        }
        if (ends) {
            const older = IDBKeyRange.upperBound(generation, true);
            const index = tx.objectStore('objects').index('generation');
            for (const key of await index.getAllKeys(older)) await tx.objectStore('objects').delete(key);
            await rows.drop(tx, { olderThan: generation });
        }
        if (rules) await putMeta(meta, 'rules', rules);
        await putMeta(meta, 'pull', {
            ...now,
            cursor: page.cursor,
            generation,
            resetting: resetting && page.more,
            whole: now.whole || ends,
            wholeIn: ends ? now.number : now.wholeIn,
            open: page.more,
            nextBlock: next,
            again: now.again === true && !ends,
        });
        return true;
    });
    if (!stored) return false;

    await vault.heard();
    const news = page.items.filter((i) => i.kind !== 'command');
    const changed = new Set(news.map((i) => topics[i.kind] ?? 'forms'));
    if (ends) for (const t of [...Object.values(topics), 'forms' as const]) changed.add(t);
    if (changed.size > 0) vault.changed(...changed);
    return true;
}

const idsOf = (items: PageItem[], kind: string) => items.filter((i) => i.kind === kind).map((i) => i.id);

function rowsByList(items: PageItem[]): Map<string, PulledRow[]> {
    const lists = new Map<string, PulledRow[]>();
    for (const { kind, id, data } of items) {
        if (kind !== 'entity') continue;
        const list = data.list as string;
        const rows = lists.get(list) ?? [];
        rows.push({
            id,
            uuid: data.uuid as string,
            label: data.label as string,
            version: data.version as number,
            data: textValues(data.data as Record<string, unknown>),
        });
        lists.set(list, rows);
    }
    return lists;
}

function textValues(data: Record<string, unknown>): Record<string, string> {
    return Object.fromEntries(
        Object.entries(data).map(([k, v]) => [k, typeof v === 'string' ? v : String(v ?? '')]),
    );
}
