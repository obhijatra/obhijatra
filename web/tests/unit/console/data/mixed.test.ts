// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { correctable } from '@/console/areas/data/form';
import { makeExport } from '@/console/areas/data/opened/export';
import { OpenedForm } from '@/console/areas/data/opened/form';
import type { Bytes } from '@/device/crypto/encoding';
import { sha256 } from '@/device/crypto/hash';
import type { RecordDetail, RecordOut, RecordRevision } from '@/lib/api/types.gen';
import { household, recordOf } from './household';

// A form can change to end-to-end encryption while it has records. Those that the server could read
// stay readable, and a correction that is sent later is sealed with its photos.

const bytes = (text: string) => new TextEncoder().encode(text) as Bytes;

// Stands in for sealing: a mark in front.
vi.mock('@/device/crypto/background', () => ({
    openOpener: async () => ({
        open: async (sealed: Bytes) => {
            const text = new TextDecoder().decode(sealed);
            if (!text.startsWith('sealed:')) throw new Error('not a sealed file');
            return new TextEncoder().encode(text.slice(7));
        },
        close: () => {},
    }),
}));

const xml = (instance: string, name: string) =>
    `<data id="household" version="1"><name>${name}</name><photo>a.jpg</photo>` +
    `<meta><instanceID>${instance}</instanceID><instanceName>${name}</instanceName></meta></data>`;

const revision = (n: number, instance: string, base: number): RecordRevision => ({
    revision: n,
    base,
    instance,
    version: 'v1',
    source: 'device',
    account: 'karim',
    name: 'Karim Ali',
    note: '',
    conflict: false,
    at: 1,
    differences: [],
    more: false,
    kept: [],
});

const photo = { name: 'a.jpg', type: 'image/jpeg', size: 5 };
const of = (type: string, body: string) => new Response(body, { headers: { 'content-type': type } });

/** What the server has: a readable record, and later a sealed correction. */
let detail: RecordDetail;
let answers: Record<string, () => Response>;

beforeEach(async () => {
    detail = {
        record: recordOf('a', { files: 1 }),
        form: 'f1',
        project: 'p1',
        data: { name: 'Rina', photo: photo.name },
        made_with: { model: '', os: '', app: '' },
        flags: [],
        files: [photo],
        missing: [],
        extra: [],
        revisions: [revision(1, 'uuid:a', 0)],
        events: [],
        same_instance: [],
        link_name: '',
        link_person: '',
    };
    const blob = '1'.repeat(64);
    const again = { ...photo, sha256: await sha256(bytes('photo')), blob };
    const content = { format: 'obhijatra-content/1', instance: xml('uuid:b', 'Asha'), files: [again] };
    const at = '/api/v1/submissions/a';
    answers = {
        [at]: () => Response.json(detail),
        [`${at}/xml?revision=1`]: () => of('application/xml; charset=utf-8', xml('uuid:a', 'Rina')),
        [`${at}/xml?revision=2`]: () => of('application/octet-stream', `sealed:${JSON.stringify(content)}`),
        [`${at}/files/a.jpg?revision=1`]: () => of('image/jpeg', 'photo'),
        [`${at}/files/${blob}?revision=2`]: () => of('application/octet-stream', 'sealed:photo'),
    };
    vi.stubGlobal('fetch', async (url: string) => {
        const { pathname, search } = new URL(url, 'https://survey.test');
        return answers[pathname + search]?.() ?? Response.json({ code: 'not_found' }, { status: 404 });
    });
});
afterEach(() => vi.unstubAllGlobals());

function correct(): void {
    detail.record = recordOf('a', { instance: 'uuid:b', revision: 2, sealed: true });
    detail.data = null;
    detail.files = [{ name: '1'.repeat(64), type: '', size: 200 }];
    detail.revisions = [revision(2, 'uuid:b', 1), ...detail.revisions];
}

const open = () => OpenedForm.with('f1', household, { recipient: 'r', fingerprint: 'f', secret: 's' });
const textOf = async (blob: Blob) => [blob.type, await blob.text()];

describe('a form that became end-to-end encrypted while it had records', () => {
    it('shows a record that was readable as it is', async () => {
        const form = await open();
        expect(await form.record('a')).toEqual(detail);
        expect(await form.xml('a')).toBe(xml('uuid:a', 'Rina'));
        expect(await textOf(await form.file('a', 'a.jpg'))).toEqual(['image/jpeg', 'photo']);
        const files = await form.files('a', new AbortController().signal);
        expect(files.map((f) => f.name)).toEqual(['a.jpg']);
        expect(await files[0]!.read()).toEqual(bytes('photo'));
    });

    it('shows a sealed correction, what it changed, and the photos of both', async () => {
        correct();
        const form = await open();
        const now = await form.record('a');
        expect(now.data).toMatchObject({ name: 'Asha' });
        expect(now.files).toEqual([photo]);
        expect(now.missing).toEqual([]);
        expect(now.revisions[0]!.differences).toContainEqual({
            path: 'name',
            at: 'name',
            from: 'Rina',
            to: 'Asha',
        });
        expect(await textOf(await form.file('a', 'a.jpg'))).toEqual(['image/jpeg', 'photo']);
        expect(await textOf(await form.file('a', 'a.jpg', 1))).toEqual(['image/jpeg', 'photo']);
    });

    it('counts and exports the records from before the change with those from after it', async () => {
        const rows: RecordOut[] = [recordOf('a'), recordOf('c', { sealed: true, title: '' })];
        answers['/api/v1/forms/f1/submissions/query'] = () =>
            Response.json({ rows, cursor: '', total: 2, more: false });
        const content = { format: 'obhijatra-content/1', instance: xml('uuid:c', 'Mina'), files: [] };
        answers['/api/v1/submissions/c/xml?revision=1'] = () =>
            of('application/octet-stream', `sealed:${JSON.stringify(content)}`);
        const form = await open();

        const table = await form.page({ records: {}, sort: '@received', desc: false, fields: ['name'] });
        expect(table.rows.map((r) => r.values['name']).sort()).toEqual(['Mina', 'Rina']);
        expect(form.state).toMatchObject({ damaged: 0, otherKey: 0 });
        const charts = await form.summary({ records: {}, questions: ['name'] });
        expect(charts.questions[0]).toMatchObject({ answered: 2, empty: 0 });
        const { file } = await makeExport(form, household, {
            asked: { format: 'csv', records: {}, fields: ['name'], time_zone: 'UTC' },
            name: 'household',
            signal: new AbortController().signal,
            progress: () => {},
        });
        expect((await file.text()).trim().split(/\r?\n/).sort()).toEqual([
            '_record,name',
            'a,Rina',
            'c,Mina',
        ]);
    });

    it('offers no correction here, because the server would read it', () => {
        const before = recordOf('a');
        expect(correctable({ sealed: false }, before)).toBe(true);
        expect(correctable({ sealed: true }, before)).toBe(false);
        expect(correctable({ sealed: true }, recordOf('b', { sealed: true }))).toBe(false);
        expect(correctable({ sealed: false }, recordOf('c', { deleted_at: 1 }))).toBe(false);
    });
});
