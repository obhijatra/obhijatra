// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterAll, beforeAll, expect, it } from 'vitest';
import { openBrowser, type EngineBrowser } from './browser';

let browser: EngineBrowser;
beforeAll(async () => {
    browser = await openBrowser();
}, 120_000);
afterAll(() => browser?.close());

const choosesFrom = (xform: string, file: string): Promise<string | null> =>
    browser.page.evaluate(([x, f]) => globalThis.tools.choosesFrom(x!, f!), [xform, file]);

/** A form with these lists, of which each has a file, and these questions. */
const form = (body: string, lists: Record<string, string> = { wells: 'jr://file-csv/wells.csv' }) =>
    `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml">
  <h:head><h:title>Visit</h:title><model>
    <instance><data id="visit"><well/><other/><part><well/></part></data></instance>
    ${Object.entries(lists)
        .map(([id, src]) => `<instance id="${id}" src="${src}"/>`)
        .join('')}
    <instance id="own"><root><item><name>a</name><label>A</label></item></root></instance>
  </model></h:head>
  <h:body>${body}</h:body>
</h:html>`;

const select = (ref: string, nodeset: string, value = 'name', kind = 'select1') =>
    `<${kind} ref="${ref}"><label>Which?</label><itemset nodeset="${nodeset}"><value ref="${value}"/><label ref="label"/></itemset></${kind}>`;

const wells = `instance('wells')/root/item`;

it.each([
    ['a list', select('/data/well', wells), '/data/well'],
    [
        'the first of two',
        select('/data/other', `instance('own')/root/item`) + select('/data/well', wells),
        '/data/well',
    ],
    [
        'a list with a filter',
        select('/data/well', `${wells}[village = /data/other and depth &gt; 3]`),
        '/data/well',
    ],
    ['a list in a random order', select('/data/well', `randomize(${wells}[depth &gt; 3], 7)`), '/data/well'],
    [
        'a question in a group',
        `<group ref="/data/part">${select('/data/part/well', wells)}</group>`,
        '/data/part/well',
    ],
    [
        'a question before the entries of a repeat',
        `<group ref="/data/part"><repeat nodeset="/data/part">${select('/data/part/well', wells)}</repeat></group>` +
            select('/data/well', wells),
        '/data/well',
    ],
    [
        'a search',
        `<select1 ref="/data/well" appearance="minimal search('wells', 'matches', 'village', /data/other)"><label>Which?</label><item><label>label</label><value>name</value></item></select1>`,
        '/data/well',
    ],
])('finds the question that asks for a row: %s', async (_, body, path) => {
    expect(await choosesFrom(form(body), 'Wells.csv')).toBe(path);
});

it.each([
    ['there is none', '<input ref="/data/well"><label>Which?</label></input>'],
    ['it asks for several rows', select('/data/well', wells, 'name', 'select')],
    [
        'it is in a repeat',
        `<group ref="/data/part"><repeat nodeset="/data/part">${select('/data/part/well', wells)}</repeat></group>`,
    ],
    ['it asks for a value of the rows', select('/data/well', wells, 'village')],
    ['it asks for something else', select('/data/well', `instance('own')/root/item`)],
    ['its choices are written in a way that is not known', select('/data/well', '/data/part/well')],
    ['its choices cannot be read', select('/data/well', `instance('wells'/root`)],
    [
        'it searches another file',
        `<select1 ref="/data/well" appearance="search('pumps')"><label>Which?</label><item><label>label</label><value>name</value></item></select1>`,
    ],
])('finds no such question when %s', async (_, body) => {
    expect(await choosesFrom(form(body), 'wells.csv')).toBeNull();
});

it('knows a file by its name, however the form writes it', async () => {
    const asked = select('/data/well', `instance('a list')/root/item`);
    expect(await choosesFrom(form(asked, { 'a list': 'jr://file/Our%20wells.csv' }), 'our wells.csv')).toBe(
        '/data/well',
    );
    expect(await choosesFrom(form(asked, { 'a list': 'jr://file/wells.csv' }), 'our wells.csv')).toBeNull();
});
