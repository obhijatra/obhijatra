// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Shared lists while there is no connection: a tree that was registered this morning can be chosen in
// the form for visits this afternoon. What this device changed stays on top of the version it was made
// on, and is taken off when the server has dealt with all of it.
import { describe, expect, it } from 'vitest';
import { Field, answer, at, noNetwork } from './field';
import type { FakeServer } from './server';
import { type Shown, forms, newTree, oak, palm, visit } from './shared/entities';
import { goodPin } from './shared/place';

const minute = 60_000;

const putRow = (s: FakeServer, row: string, label: string, height: string, version = 1) =>
    s.put('entity', `id-of-${row}`, {
        list: 'list-1',
        uuid: row,
        label,
        version,
        owner: '',
        data: { tree_name: label, height },
    });

const ready = () =>
    Field.ready((s) => {
        s.put('list', 'list-1', {
            project: 'project-1',
            name: 'trees',
            title: 'Trees',
            properties: ['tree_name', 'height'],
        });
        putRow(s, oak, 'Oak', '12');
        const attachments = [{ name: 'trees.csv', list: 'list-1' }];
        s.addForm('new', { name: 'New tree' }, forms.new);
        s.addForm('visit', { name: 'Visit a tree', attachments }, forms.change);
    });

/** The rows of the table that the form for visits gets, without the names of the columns. */
async function table(f: Field): Promise<string[][]> {
    const csv = await f.do(() => f.vault.library.attachment('visit-v1', 'trees.csv'));
    const [head, ...rows] = ((await csv?.text()) ?? '').trimEnd().split('\r\n');
    expect(head).toBe('name,label,__version,__trunkVersion,__branchId,tree_name,height');
    return rows.map((r) => r.split(','));
}

/** The same without the ID of the run of changes. */
const plain = async (f: Field) => (await table(f)).map((r) => r.toSpliced(4, 1).join());

/** What the form shows of a tree now, and what a record says about it later. */
async function shownOf(f: Field, tree: string): Promise<Shown> {
    const [, , base = '', trunk = '', branch = ''] = (await table(f)).find(([row]) => row === tree) ?? [];
    return { base, trunk, branch };
}

/** Finishes a visit to a tree, filled in with the table as it is now or as it was earlier. */
async function visits(f: Field, tree: string, height: string, o: { shown?: Shown; corrects?: string } = {}) {
    const { shown = await shownOf(f, tree), ...more } = o;
    return f.record({ form: 'visit', xml: visit(tree, height, shown), ...more });
}

const branchOf = async (f: Field, tree: string) => (await shownOf(f, tree)).branch;

describe('lists without a connection', () => {
    it('have what this device registered, also after the app was closed', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        await f.record({ form: 'new', xml: newTree(palm, 'Palm', '3') });
        const before = await branchOf(f, oak);
        await visits(f, palm, '4');
        await visits(f, oak, '13');
        await visits(f, oak, '14');
        const now = [`${oak},Oak,3,1,Oak,14`, `${palm},Palm 3 m,2,,Palm,4`];
        expect(await plain(f)).toEqual(now);
        const branches = (await table(f)).map((r) => r[4]);
        expect(new Set(branches).size).toBe(2);
        // The first change carries the name of its run already.
        expect(branches[0]).toBe(before);
        await f.reopen({ unlock: true });
        expect(await plain(f)).toEqual(now);
        // It is the same run of changes until the server has dealt with it.
        expect((await table(f)).map((r) => r[4])).toEqual(branches);
        const view = await f.do(() => f.vault.rows.list('list-1'));
        expect([view.size, view.has(palm)]).toEqual([2, true]);
        expect(view.names().filter((r) => r.label.startsWith('Palm'))).toEqual([
            { uuid: palm, label: 'Palm 3 m' },
        ]);
        expect(await f.do(() => f.vault.rows.row('list-1', palm))).toMatchObject({
            uuid: palm,
            label: 'Palm 3 m',
            version: 2,
            trunk: 0,
            data: { tree_name: 'Palm', height: '4' },
        });
    });

    it('say when they were changed here, and which records are about which row', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        const begun = f.world.now;
        f.world.now += 5 * minute;
        const { id: draft } = await f.draft({ form: 'visit', xml: visit(oak, '13', await shownOf(f, oak)) });
        const about = async (row: string) =>
            (await f.do(() => f.vault.records.list('draft', 'final', 'sent')))
                .filter((r) => r.about.includes(row))
                .map((r) => `${r.state} ${r.id === draft ? 'draft' : r.form}`);
        expect([await about(oak), await about(palm)]).toEqual([['draft draft'], []]);
        // The person has chosen another one.
        await f.do(() => f.vault.records.save(draft, { xml: newTree(palm, 'Palm', '3')(''), title: '' }));
        expect([await about(oak), await about(palm)]).toEqual([[], ['draft draft']]);
        await visits(f, oak, '14');
        expect([await about(oak), await about(palm)]).toEqual([['waiting visit'], ['draft draft']]);
        const [changed] = await f.do(() => f.vault.rows.lines('list-1', ['height']));
        expect(changed).toMatchObject({ uuid: oak, values: ['14'] });
        expect(changed!.at).toBeGreaterThanOrEqual(begun + 5 * minute);
    });

    it('do not change for a draft, nor for a list of another project', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        await f.draft({ form: 'new', xml: newTree(palm, 'Palm', '3') });
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
        f.direct();
        f.server.addForm('new', { project: 'project-2' }, forms.new);
        f.server.fail = () => 'busy';
        await f.sync();
        await f.record({ form: 'new', xml: newTree(palm, 'Palm', '3') });
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
    });

    it('have the change once when two visits were begun side by side', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        const shown = await shownOf(f, oak);
        await visits(f, oak, '13', { shown });
        // The next form cannot tell the two apart, and the server compares both with version 1.
        await visits(f, oak, '14', { shown });
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,14`]);
    });

    it('do not show a change that was made on a row which is not shown here', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        await visits(f, oak, '13', { shown: { base: '7', trunk: '7', branch: 'b' } });
        await visits(f, palm, '13', { shown: { base: '1', trunk: '1', branch: 'b' } });
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
        await visits(f, oak, '14');
        await visits(f, oak, '99', { shown: { base: '2', trunk: '1', branch: 'of another device' } });
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,14`]);
    });
});

describe('an edit of a record', () => {
    it('changes no row that the record has changed before, whatever revision did it', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        const first = await visits(f, oak, '13');
        const second = await visits(f, oak, '99', { corrects: first.id });
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        await visits(f, oak, '98', { corrects: second.id });
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        // Another record may, of course.
        await visits(f, oak, '14');
        expect(await plain(f)).toEqual([`${oak},Oak,3,1,Oak,14`]);
    });

    it('counts for any other row, once', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        const first = await f.record({ form: 'new', xml: newTree(palm, 'Palm', '3', '0') });
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
        // The person had said that the tree is not to be kept, and corrects this.
        const xml = newTree(palm, 'Palm', '3');
        const second = await f.record({ form: 'new', xml, corrects: first.id });
        const now = [`${oak},Oak,1,1,Oak,12`, `${palm},Palm 3 m,1,,Palm,3`];
        expect(await plain(f)).toEqual(now);
        await f.record({ form: 'new', xml: newTree(palm, 'Date palm', '5'), corrects: second.id });
        expect(await plain(f)).toEqual(now);
    });

    // The server judges by the same rule: only the revisions to which an edit goes back count.
    it('counts again when an earlier one was put aside and the record is corrected once more', async () => {
        const f = await ready();
        putRow(f.server, palm, 'Palm', '3');
        await f.sync();
        const first = await visits(f, oak, '4');
        await f.sync();
        f.server.quarantine = () => 'edit_not_allowed';
        await visits(f, palm, '4', { corrects: first.id });
        const tree = async () => (await plain(f)).find((r) => r.startsWith(palm));
        expect(await tree()).toBe(`${palm},Palm,2,1,Palm,4`);
        await f.sync();
        f.server.review(first.instance, 'has_issues', { may_edit: true, lists: 'done' });
        await f.sync();
        expect(await tree()).toBe(`${palm},Palm,1,1,Palm,3`);
        f.server.quarantine = () => undefined;
        await visits(f, palm, '4', { corrects: first.id });
        expect(await tree()).toBe(`${palm},Palm,2,1,Palm,4`);
    });
});

describe('what this device changed', () => {
    it('stays on the version it was made on until the server has dealt with it', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        await visits(f, oak, '13');
        f.direct();
        // Somebody else changes the row, and the server cannot take the record yet.
        putRow(f.server, oak, 'Old oak', '12', 2);
        f.server.fail = () => 'busy';
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        // The next visit goes on from what is shown, not from what is stored.
        const { branch } = await shownOf(f, oak);
        await visits(f, oak, '14');
        expect(await shownOf(f, oak)).toEqual({ base: '3', trunk: '1', branch });
        f.server.fail = () => undefined;
        f.server.lists = () => 'waiting';
        await f.sync();
        await f.sync();
        expect([f.server.records.size, f.state.unsent]).toEqual([2, 0]);
        expect(await plain(f)).toEqual([`${oak},Oak,3,1,Oak,14`]);
        // Not even a complete state takes away what waits for a person at the office.
        f.server.startAgain();
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,3,1,Oak,14`]);
        for (const instance of f.server.records.keys())
            f.server.review(instance, 'received', { lists: 'done' });
        putRow(f.server, oak, 'Old oak', '14', 4);
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Old oak,4,4,Old oak,14`]);
        expect(await branchOf(f, oak)).not.toBe(branch);
    });

    it('does not go because a record of another form with the same ID was dealt with', async () => {
        const f = await ready();
        f.server.lists = () => 'waiting';
        const mine = await visits(f, oak, '13');
        await f.sync();
        const [device] = f.server.devices.values();
        const twin = { instance: mine.instance, form: 'other', state: 'received', note: '', revision: 1 };
        f.server.put('submission', 'z-twin', { ...twin, may_edit: false, lists: 'done' }, device!.account);
        await f.sync();
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        f.server.review(mine.instance, 'received', { lists: 'done' });
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
    });

    it('goes when all of it is dealt with, and not piece by piece', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        const first = await visits(f, oak, '13');
        await visits(f, oak, '14');
        f.server.fail = (m) => (m.instance === first.instance ? undefined : 'busy');
        f.direct();
        await f.sync();
        await f.sync();
        expect([f.server.records.size, f.state.unsent]).toEqual([1, 1]);
        putRow(f.server, oak, 'Oak', '13', 2);
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,3,1,Oak,14`]);
        f.server.fail = () => undefined;
        await f.sync();
        await f.sync();
        // What the server made of the second one comes with the row, or is nothing.
        expect(await plain(f)).toEqual([`${oak},Oak,2,2,Oak,13`]);
    });

    it('does not go by a pull that began before the receipt came', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        await f.record({ form: 'new', xml: newTree(palm, 'Palm', '3') });
        f.direct();
        // The server has the record, and its item comes with the same exchange, but the receipt gets lost.
        let lost = true;
        f.between(
            at('POST', '/packages', (next) => async (...args) => {
                const reply = await next(...args);
                if (lost) putRow(f.server, palm, 'Palm 3 m', '3');
                return lost ? answer(502) : reply;
            }),
        );
        await f.sync();
        expect([f.server.records.size, f.state.unsent]).toEqual([1, 1]);
        // The row is here, and so is the change: it is the same row, once.
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`, `${palm},Palm 3 m,1,,Palm,3`]);
        lost = false;
        await f.sync();
        await f.sync();
        expect(f.state.unsent).toBe(0);
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`, `${palm},Palm 3 m,1,1,Palm 3 m,3`]);
    });

    it('goes when the server does not have the record any more', async () => {
        const f = await ready();
        f.server.lists = () => 'waiting';
        const made = await f.record({ form: 'new', xml: newTree(palm, 'Palm', '3') });
        const seen = await visits(f, oak, '13');
        await f.sync();
        await f.sync();
        const both = [`${oak},Oak,2,1,Oak,13`, `${palm},Palm 3 m,1,,Palm,3`];
        expect(await plain(f)).toEqual(both);
        // One was deleted by a person at the office. The other is missing after a complete state.
        f.server.delete('submission', f.server.itemOf(made.instance));
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        f.server.startAgain((c) => c.id === f.server.itemOf(seen.instance));
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
    });

    it('goes when the server refuses the record for good, and stays while the form or the role may come back', async () => {
        const f = await ready();
        f.server.reject = () => 'not_allowed';
        await visits(f, oak, '13');
        await f.sync();
        await f.sync();
        expect(f.state.attention).toBe(1);
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        f.server.reject = () => 'unknown_form';
        await visits(f, oak, '14');
        await f.sync();
        await f.sync();
        expect(f.state.attention).toBe(2);
        expect(await plain(f)).toEqual([`${oak},Oak,3,1,Oak,14`]);
        f.server.reject = () => 'too_large';
        await f.record({ form: 'new', xml: newTree(palm, 'Palm', '3') });
        await f.sync();
        await f.sync();
        expect(f.state.attention).toBe(3);
        expect(await plain(f)).toEqual([`${oak},Oak,3,1,Oak,14`]);
    });

    it('stays when the server says that the row is gone, until it has dealt with the change', async () => {
        const f = await ready();
        f.server.lists = () => 'waiting';
        const { instance } = await visits(f, oak, '13');
        await f.sync();
        f.server.delete('entity', `id-of-${oak}`);
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        f.server.review(instance, 'received', { lists: 'done' });
        await f.sync();
        expect(await plain(f)).toEqual([]);
        // A change of a row that is not there does not bring it back.
        await visits(f, oak, '14', { shown: { base: '1', trunk: '1', branch: 'b' } });
        expect(await plain(f)).toEqual([]);
    });

    it('can be received while the store is locked', async () => {
        const f = await ready();
        f.world.network = noNetwork;
        await visits(f, oak, '13');
        await f.reopen({ unlock: false });
        f.direct();
        await f.sync();
        expect(f.server.records.size).toBe(1);
        await f.world.pass(minute);
        putRow(f.server, oak, 'Oak', '15', 2);
        await f.do(() => f.vault.unlock(goodPin));
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,2,2,Oak,15`]);
    });

    it('goes also when the record itself was deleted here before', async () => {
        const f = await ready();
        f.server.lists = () => 'waiting';
        const { instance } = await visits(f, oak, '13');
        await f.sync();
        f.world.now += 31 * 24 * 60 * minute;
        await f.reopen({ unlock: false });
        await f.sync();
        await f.do(() => f.vault.unlock(goodPin));
        await f.sync();
        expect(await f.states()).toEqual([]);
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        f.server.review(instance, 'received', { lists: 'done' });
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
    });

    it('goes also when no copy of the record is kept and it was corrected before it was sent', async () => {
        const f = await ready();
        const settings = { auto_send: true, keep_sent_days: 0, allow_edit_sent: true };
        const attachments = [{ name: 'trees.csv', list: 'list-1' }];
        f.server.addForm('visit', { name: 'Visit a tree', attachments, settings }, forms.change);
        await f.sync();
        f.world.network = noNetwork;
        const first = await visits(f, oak, '13');
        const second = await visits(f, oak, '13', { corrects: first.id });
        const third = await visits(f, oak, '13', { corrects: second.id });
        f.server.lists = () => 'waiting';
        f.direct();
        await f.sync();
        await f.sync();
        expect([f.server.records.size, f.state.unsent]).toEqual([3, 0]);
        expect(await f.states()).toEqual([]);
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        f.server.review(third.instance, 'received', { lists: 'done' });
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
    });

    it('and when the person has joined again before anything was heard about it', async () => {
        const f = await ready();
        const settings = { auto_send: true, keep_sent_days: 0, allow_edit_sent: true };
        const attachments = [{ name: 'trees.csv', list: 'list-1' }];
        f.server.addForm('visit', { name: 'Visit a tree', attachments, settings }, forms.change);
        await f.sync();
        f.world.network = noNetwork;
        const first = await visits(f, oak, '13');
        const second = await visits(f, oak, '13', { corrects: first.id });
        f.server.lists = () => 'waiting';
        f.direct();
        f.between(at('GET', '/pull', () => async () => answer(502)));
        await f.sync();
        await f.sync();
        expect([f.server.records.size, await f.states()]).toEqual([2, []]);
        const old = f.person;
        await f.join([...f.server.devices.values()][0]?.account);
        await f.do(async () => {
            await f.device.openEarlier(old, goodPin);
            await f.device.bringOver(old, f.person);
        });
        f.direct();
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,2,1,Oak,13`]);
        f.server.review(second.instance, 'received', { lists: 'done' });
        await f.sync();
        expect(await plain(f)).toEqual([`${oak},Oak,1,1,Oak,12`]);
    });
});
