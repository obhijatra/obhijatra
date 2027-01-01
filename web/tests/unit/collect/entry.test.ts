// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Work that starts from an entry of a shared list: the forms that go with it, and a record that begins with it.
import { beforeAll, describe, expect, it, vi } from 'vitest';
import { aboutQuery, readAbout } from '@/collect/state/about';
import { formsFor, questionFor } from '@/collect/state/entry';
import { Filling, type Task } from '@/collect/state/filling';
import { t } from '@/collect/words';
import type { ListItem } from '@/device';
import type { OpenedForm } from '@/fill';
import { Field } from '../device/field';
import { forms as conformance, oak, palm, visit } from '../device/shared/entities';

// Reading a form needs a browser. tests/unit/engine/chooses.test.ts does it in one.
vi.mock('@/engine/chooses', () => ({
    choosesFrom: (xform: string, file: string) => {
        if (xform.includes('made up')) throw new Error('not a form');
        return file === 'trees.csv' && /<select1 ref="\/data\/tree"/.test(xform) ? '/data/tree' : null;
    },
}));

beforeAll(() => t.load());

const trees = { project: 'project-1', name: 'trees', title: 'Trees', properties: ['height'] };
const attachments = [{ name: 'trees.csv', list: 'list-1' }];

/** A phone with forms of all kinds and two trees, of which one may say which forms go with it. */
const ready = (properties = trees.properties, oaks: Record<string, string> = {}) =>
    Field.ready((s) => {
        s.put('list', 'list-1', { ...trees, properties });
        s.put('list', 'list-2', { ...trees, name: 'wells' });
        [oak, palm].forEach((uuid, i) =>
            s.put('entity', `id-${i}`, {
                list: 'list-1',
                uuid,
                label: ['Oak', 'Palm'][i],
                version: 1,
                owner: '',
                at: 1000,
                data: { height: '3', ...(i === 0 && oaks) },
            }),
        );
        const form = (id: string, more: object = {}, xform = conformance.change) =>
            s.addForm(id, { name: id, xml_form_id: `tree-${id}`, attachments, ...more }, xform);
        form('visit');
        form('cut');
        form('closed', { state: 'closed' });
        form('elsewhere', { project: 'project-2' });
        form('plant', {}, conformance.new);
        form('broken', {}, 'made up');
        form('wells', { attachments: [{ name: 'trees.csv', list: 'list-2' }] });
        form('file', { attachments: [] });
    });

const offered = (f: Field, row: string): Promise<string[]> =>
    f.do(async () => {
        const list = (await f.vault.library.one<ListItem>('list', 'list-1'))!;
        const found = await formsFor(f.vault, list, (await f.vault.rows.row('list-1', row))!);
        return found.map((x) => x.id).sort();
    });

describe('the forms that go with an entry', () => {
    it('are the open ones of its project that ask for an entry of its list', async () => {
        const f = await ready();
        expect(await offered(f, oak)).toEqual(['cut', 'visit']);
        const question = (version: string, list = 'list-1') =>
            f.do(() => questionFor(f.vault, version, list));
        expect(await question('visit-v1')).toBe('/data/tree');
        expect(await question('wells-v1', 'list-2')).toBe('/data/tree');
        for (const version of ['wells-v1', 'plant-v1', 'broken-v1', 'file-v1', 'nothing'])
            expect(await question(version)).toBe(null);
    });

    it('are those that the column "forms" names, where the list has one', async () => {
        const f = await ready(['height', 'forms'], { forms: ' tree-visit  tree-wells tree-vis ' });
        expect(await offered(f, oak)).toEqual(['visit']);
        expect(await offered(f, palm)).toEqual([]);
    });

    it('can have IDs with spaces in them', async () => {
        const f = await ready(['height', 'forms'], { forms: 'tree-cut  Tree\nvisit' });
        const form = (id: string, xml_form_id: string) =>
            f.server.addForm(id, { name: id, xml_form_id, attachments }, conformance.change);
        form('spaced', 'Tree visit');
        form('longer', 'Tree visit 2');
        await f.sync();
        expect(await offered(f, oak)).toEqual(['cut', 'spaced']);
    });
});

/** The page for filling in, with a question that offers these entries. */
async function begin(f: Field, task: Task, choices: string[], relevant = true) {
    const filling = await f.do(() => Filling.open(f.engine, task));
    let answer = '';
    const question = {
        kind: 'question',
        type: 'select_one',
        label: { plain: 'Which tree?' },
        readonly: false,
        choices: choices.map((value) => ({ value })),
        setValue: (v: string) => void (answer = v),
    };
    const find = (path: string) => (relevant && path === '/data/tree' ? question : undefined);
    const session = { find, outline: [], language: '', save: () => ({ xml: '<data/>', files: [] }) };
    const why = filling.opened({ session, form: { languages: [] } } as unknown as OpenedForm);
    return { filling, why, answer };
}

describe('a record that begins with an entry', () => {
    const about = { list: 'list-1', row: oak };

    it('has it chosen, and leaves nothing behind when nothing else was answered', async () => {
        const f = await ready();
        const { filling, why, answer } = await begin(f, { form: 'visit', about }, [palm, oak]);
        expect([why, answer]).toEqual([null, oak]);
        await f.do(() => filling.save({ xml: '<data/>', at: null, language: '', files: [] }));
        expect(await f.do(() => f.vault.records.list('draft'))).toEqual([]);
    });

    it('does not begin when its question does not offer the entry', async () => {
        const f = await ready();
        const filtered = await begin(f, { form: 'visit', about }, [palm]);
        expect([filtered.why, filtered.answer]).toEqual([{ question: 'Which tree?', entry: 'Oak' }, '']);
        const hidden = await begin(f, { form: 'visit', about }, [oak], false);
        expect(hidden.why).toEqual({ question: '', entry: 'Oak' });
        // The office has given out another version since.
        const unasked = await begin(f, { form: 'plant', about }, []);
        expect(unasked.why).toEqual({ question: '', entry: 'Oak' });
    });

    it('does not begin with an entry that the office has taken away, and that is why', async () => {
        const f = await ready();
        f.server.delete('entity', 'id-0');
        await f.sync();
        // The question is on the screen as always. It offers the other entries.
        const { why, answer } = await begin(f, { form: 'visit', about }, [palm]);
        expect(answer).toBe('');
        expect(why).toMatchObject({ entry: null });
    });

    it('begins as always when nobody asked for one', async () => {
        const f = await ready();
        expect((await begin(f, { form: 'visit' }, [])).why).toBe(null);
    });

    it('is found again on the page of the entry', async () => {
        const f = await ready();
        await f.record({ form: 'visit', xml: visit(oak, '4') });
        const all = await f.do(() => f.vault.records.list('final', 'sent'));
        expect(all.map((r) => [r.about.includes(oak), r.about.includes(palm)])).toEqual([[true, false]]);
    });

    it('is asked for by an address', () => {
        const query = Object.fromEntries(new URLSearchParams(aboutQuery({ list: 'a b', row: 'x&y=1' })));
        expect(readAbout(query)).toEqual({ list: 'a b', row: 'x&y=1' });
        for (const q of [{}, { list: 'a' }, { list: 'a', row: ['b', 'c'] }])
            expect(readAbout(q)).toBe(undefined);
    });
});
