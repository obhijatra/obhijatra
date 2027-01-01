// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { settingOf } from '@/console/areas/builder/model/settings';
import { formIdIn } from '@/console/areas/forms/bring';
import {
    copyVersion,
    createEmpty,
    emptyBook,
    emptyXForm,
    freeId,
    idFor,
    renamedXForm,
} from '@/console/areas/forms/copy';
import { draftOf } from '@/console/areas/forms/parts';
import { draftFrom, saveSource } from '@/console/areas/forms/save';
import type { Workbook } from '@/converter/types';
import { Attempt } from '@/lib/api/attempt';
import type { FormOut, FormVersionDetail } from '@/lib/api/types.gen';
import { book, sheet } from './forms';
import { pretend } from './pretended';

// New forms that nobody brings as a file.

// happy-dom's documents do not know "*" as a namespace.
beforeEach(() => {
    const parse = DOMParser.prototype.parseFromString;
    vi.spyOn(DOMParser.prototype, 'parseFromString').mockImplementation(function (
        this: DOMParser,
        xml,
        type,
    ) {
        const doc = parse.call(this, xml, type);
        const named = (name: string) =>
            [...doc.querySelectorAll('*')].filter((x) => x.tagName.split(':').at(-1) === name);
        return Object.assign(doc, { getElementsByTagNameNS: (_: string, name: string) => named(name) });
    } as typeof parse);
});
afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
});

const project = (...ids: string[]) =>
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify(ids.map((x) => ({ xml_form_id: x })))));

test('A form ID that is free, whatever the letters', async () => {
    project();
    expect(await freeId('p', 'visit')).toBe('visit');
    project('Visit', 'visit_2', 'other');
    expect(await freeId('p', 'visit')).toBe('visit_3');
    expect(await freeId('p', 'visit_2')).toBe('visit_3');
    expect(await freeId('p', 'visits')).toBe('visits');
});

test('A title in Bangla gives an ID that every server takes', async () => {
    project();
    for (const title of ['নলকূপ জরিপ ২০২৬', 'Visit: household (round 2)', '!!!'])
        expect(await idFor('p', title)).toMatch(/^[A-Za-z_][\w.-]*$/);
});

test('An empty form has a title, an ID, and the times of begin and end', () => {
    const form = emptyBook({ title: 'নলকূপ', formId: 'wells' });
    expect(settingOf(form, 'form_title')).toBe('নলকূপ');
    expect(settingOf(form, 'form_id')).toBe('wells');
    expect(outlineOf(form).all.map((x) => x.type)).toEqual(['start', 'end']);
});

test('A finished XForm gets another ID and title, and nothing else changes', () => {
    const form = (id: string, title: string) => `<?xml version="1.0"?>
<!-- <instance><old id="visit"/></instance> -->
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml">
  <h:head><h:title>${title}</h:title><model>
    <instance><!-- the data --><data version='3' ${id}><visit/></data></instance>
    <instance id="visit"><root><item><name>visit</name></item></root></instance>
    <bind nodeset="/data/visit" type="string"/></model></h:head>
  <h:body><input ref="/data/visit"><label>পরিদর্শন</label></input></h:body></h:html>`;
    const naming = { title: 'Wells & <pumps> $&', formId: 'wells_2' };
    const next = renamedXForm(form("id='visit'", 'Visit'), naming);
    expect(next).toBe(form('id="wells_2"', 'Wells &#38; &#60;pumps&#62; $&#38;'));
    expect(formIdIn(next)).toBe('wells_2');
    // Rather no copy than one that would come under the ID of the other form.
    expect(() => renamedXForm('<html><instance/></html>', naming)).toThrow();
});

// The server keeps one form, "f", of the project "p".
const wells = book(
    sheet('survey', 'type | name | label | office note', [
        ['select_one_external well', 'well', 'Which well?', 'ask twice'],
        ['image', 'photo', 'Picture'],
    ]),
    sheet('external_choices', 'list_name | name | label', [['well', 'w1', 'Near the school']]),
    sheet('settings', 'form_title | form_id | style', [['Wells', 'wells', 'pages']]),
);
const FILES = [
    { name: 'map.png', sha256: 'sha-9' },
    { name: 'villages.csv', list: 'l1' },
    { name: 'itemsets.csv', sha256: 'sha-8' },
];
const form = { id: 'f', project: 'p', xml_form_id: 'wells', name: 'Wells' } as FormOut;
const serve = (server: ReturnType<typeof pretend>) => {
    vi.stubGlobal('fetch', server.fetch);
    return server;
};
const newest = async (): Promise<FormVersionDetail> => (await draftOf('f'))!.draft;

test('A copy has every sheet and file, and begins unfinished: nobody waits for the converter', async () => {
    const server = serve(pretend(wells));
    server.otherSaves(wells, FILES);
    const naming = { title: 'কূপ', formId: 'wells_2' };
    await copyVersion(form, await newest(), naming, new Attempt());
    const { name, draft } = server.forms[0]!;
    expect(name).toBe('কূপ');
    expect(draft.unfinished).toBe(true);
    expect(server.text(draft.xform)).toBe(emptyXForm(naming));
    const own = JSON.parse(server.text(draft.workbook)!) as Workbook;
    expect(own.sheets.slice(0, 2)).toEqual(wells.sheets.slice(0, 2));
    expect(own.sheets[2]!.rows[0]!.cells).toEqual(['কূপ', 'wells_2', 'pages']);
    // The converter makes the long lists again. The other files are there already, so nothing is sent for them.
    expect(draft.files).toEqual([
        { name: 'map.png', sha256: 'sha-9' },
        { name: 'villages.csv', list: 'l1' },
    ]);
    expect(server.uploads).toHaveLength(2);
});

test('A form made of a finished XForm is copied as it is, with all its files', async () => {
    const xform = '<html><head><title>Wells</title></head><instance><data id="wells"/></instance></html>';
    const server = serve(pretend(wells));
    server.otherSaves(null, FILES, xform);
    await copyVersion(form, await newest(), { title: 'Wells 2', formId: 'wells_2' }, new Attempt());
    const { draft } = server.forms[0]!;
    expect(draft).not.toHaveProperty('workbook');
    expect(draft.unfinished).toBeFalsy();
    expect(server.text(draft.xform)).toBe(
        xform.replace('id="wells"', 'id="wells_2"').replace('>Wells<', '>Wells 2<'),
    );
    expect(draft.files.map((x) => x.name)).toEqual(FILES.map((x) => x.name));
});

test('A form without questions, with signs in its title that XML does not take', async () => {
    const server = serve(pretend(wells));
    await createEmpty('p', { title: 'Wells & <pumps>', formId: 'wells_3' }, new Attempt());
    const { draft } = server.forms[0]!;
    expect(server.text(draft.xform)).toContain('<h:title>Wells &#38; &#60;pumps&#62;</h:title>');
    expect(formIdIn(server.text(draft.xform)!)).toBe('wells_3');
});

test('A spreadsheet is put to the draft before it is published, and nothing else of it changes', async () => {
    const server = serve(pretend(wells));
    server.otherSaves(wells, FILES);
    const before = await newest();
    const saved = await saveSource(form, before, new Blob(['the spreadsheet']), 'wells/round 2.xlsx');
    expect(server.text(saved.version.source!)).toBe('the spreadsheet');
    expect(server.saves[0]).toMatchObject({ source_name: 'wells_round 2.xlsx', files: FILES });
    expect(server.book).toEqual(wells);
    expect(saved.version.xform).toBe(before.version.xform);
    // The answer gets lost: trying again finds that it is there.
    server.otherSaves(wells, FILES);
    const again = await newest();
    server.loseAnswer();
    const put = () => saveSource(form, again, new Blob(['the spreadsheet']), 'wells.xlsx');
    await expect(put()).rejects.toMatchObject({ status: 0 });
    expect(server.text((await put()).version.source!)).toBe('the spreadsheet');
    // Somebody else has gone on with the form: it is not published without a look at it.
    const old = await newest();
    server.otherSaves(emptyBook({ title: 'Theirs', formId: 'wells' }));
    await expect(saveSource(form, old, new Blob(['another']), 'wells.xlsx')).rejects.toMatchObject({
        code: 'draft_changed',
    });
});

test('An older version becomes the draft again, only in place of the draft that was on screen', async () => {
    const server = serve(pretend(wells));
    server.publish();
    server.hold(FILES);
    const version = { version: { ...(await versionOf('v1')).version, notes: 'first' }, files: FILES };
    server.otherSaves(emptyBook({ title: 'Theirs', formId: 'wells' }));
    const shown = { ...form, draft: { saved_at: server.draft!.at } } as FormOut;
    await draftFrom(shown, version as unknown as FormVersionDetail);
    expect(server.book).toEqual(wells);
    expect(server.draft).toMatchObject({ by: 'me', unfinished: true, files: FILES });
    expect(server.saves[0]!.notes).toBe('');
    await expect(
        draftFrom({ ...form, draft: null } as unknown as FormOut, version as unknown as FormVersionDetail),
    ).rejects.toMatchObject({ code: 'draft_changed' });
});
const versionOf = async (id: string) =>
    (await (await fetch(`/api/v1/forms/f/versions/${id}`)).json()) as FormVersionDetail;
