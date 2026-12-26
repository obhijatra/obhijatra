// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// contracts/vectors/lists.json says what a form sees of a shared list after records that were made
// without internet, and what those records ask of the list. The server's tests read the same file and
// go on from there: internal/data/list_vectors_test.go.
import { expect, it } from 'vitest';
import { readEntities } from '@/device/sync/entities';
import vectors from '../../../../contracts/vectors/lists.json';
import { Field, noNetwork } from './field';
import { forms } from './shared/entities';

const xform: Record<string, string> = { 'entity-new.xml': forms.new, 'entity-change.xml': forms.change };

it.each(vectors.cases)('$name', async ({ rows, records, file }) => {
    const f = await Field.ready((s) => {
        s.put('list', 'list-1', {
            project: 'project-1',
            name: 'trees',
            title: 'Trees',
            properties: vectors.properties,
        });
        for (const row of rows) s.put('entity', `id-of-${row.uuid}`, { list: 'list-1', owner: '', ...row });
        const attachments = [{ name: 'trees.csv', list: 'list-1' }];
        for (const [name, form] of Object.entries(xform)) s.addForm(name, { name, attachments }, form);
    });
    f.world.network = noNetwork;
    const table = async () => {
        const csv = await f.do(() => f.vault.library.attachment('entity-change.xml-v1', 'trees.csv'));
        return (await csv?.text()) ?? '';
    };
    // The device makes up the branch of a row; the vectors have another one in its place.
    const branches = new Map<string, string>();
    for (const { form, xml, change } of records) {
        const { trunk, ...rest } = change;
        const asked = readEntities(xform[form] as string, xml).map((c) => ({ ...c, trunk: c.trunk ?? 0 }));
        expect(asked).toEqual([{ list: 'trees', trunk, ...rest }]);
        if (change.branch && !branches.has(change.branch)) {
            const row = (await table()).split('\r\n').find((line) => line.startsWith(change.row));
            branches.set(change.branch, /,([0-9a-f-]{36}),/.exec(row ?? '')?.[1] ?? 'none');
        }
        const own = branches.get(change.branch) ?? '';
        await f.record({ form, xml: () => (own ? xml.replace(change.branch, own) : xml) });
    }
    const text = (await table()).replace(/,([0-9a-f-]{36})(?=,)/g, (_, own: string) => {
        const branch = [...branches].find(([, made]) => made === own)?.[0];
        return `,${branch ?? '*'}`;
    });
    expect(text).toBe(`${file.join('\r\n')}\r\n`);
});
