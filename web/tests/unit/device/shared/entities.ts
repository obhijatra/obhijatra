// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { readEntities } from '@/device/sync/entities';
import changeForm from '../../../../../conformance/forms/entity-change.xml?raw';
import newForm from '../../../../../conformance/forms/entity-new.xml?raw';

export const forms = { new: newForm, change: changeForm };

export const oak = '5f0c6a2e-0001-4000-8000-00000000000a';
export const palm = '5f0c6a2e-0001-4000-8000-00000000000b';

/** A record of the form for new trees, as the form engine writes it. */
export const newTree =
    (row: string, name: string, height: string, create = '1') =>
    (instance: string) =>
        `<data xmlns:orx="http://openrosa.org/xforms" id="entity-new" version="1"><name>${name}</name>` +
        `<height>${height}</height><keep>yes</keep><meta><entity dataset="trees" create="${create}" id="${row}">` +
        `<label>${name} ${height} m</label></entity><instanceID>${instance}</instanceID></meta></data>`;

/** What the form showed of a row: its __version, __trunkVersion and __branchId. */
export interface Shown {
    base: string;
    trunk: string;
    branch: string;
}

/** A record of the form that measures a tree again. */
export const visit =
    (row: string, height: string, { base, trunk, branch }: Shown = { base: '1', trunk: '1', branch: 'x' }) =>
    (instance: string) =>
        `<data id="entity-change" version="1"><tree>${row}</tree><height>${height}</height><meta>` +
        `<entity dataset="trees" update="1" baseVersion="${base}" trunkVersion="${trunk}" branchId="${branch}" id="${row}"/>` +
        `<instanceID>${instance}</instanceID></meta></data>`;

describe('what a record does to lists', () => {
    it('is read from the record and the form', () => {
        expect(readEntities(forms.new, newTree(`UUID:${oak.toUpperCase()} `, 'Oak', '3')('uuid:1'))).toEqual([
            {
                list: 'trees',
                row: oak,
                create: true,
                update: false,
                label: 'Oak 3 m',
                values: { tree_name: 'Oak', height: '3' },
                base: 0,
                branch: '',
            },
        ]);
        expect(readEntities(forms.change, visit(oak, '13')('uuid:1'))).toMatchObject([
            { row: oak, create: false, update: true, label: '', values: { height: '13' } },
        ]);
        const versions = (shown: Shown) =>
            readEntities(forms.change, visit(oak, '13', shown)('uuid:1')).map((c) => [
                c.base,
                c.trunk,
                c.branch,
            ]);
        expect(versions({ base: '4', trunk: '3', branch: 'b-1' })).toEqual([[4, 3, 'b-1']]);
        expect(versions({ base: '1', trunk: '', branch: 'b-1' })).toEqual([[1, 0, 'b-1']]);
        expect(versions({ base: 'one', trunk: '-1', branch: '' })).toEqual([[0, 0, '']]);
    });

    it('is nothing when the form says so, or knows no lists', () => {
        expect(readEntities(forms.new, newTree(oak, 'Oak', '3', '0')('uuid:1'))).toEqual([]);
        expect(readEntities(forms.new, newTree('', 'Oak', '3')('uuid:1'))).toEqual([]);
        expect(readEntities('<h:html>no lists</h:html>', '<data>not even XML')).toEqual([]);
    });

    it('is no more than what the form declares, like on the server', () => {
        const asks = (record: string, attributes: string) =>
            record.replace(/ (create|update)="1"/, attributes);
        const [made, visited] = [newTree(oak, 'Oak', '3')('uuid:1'), visit(oak, '13')('uuid:1')];
        const read = (form: string, record: string) =>
            readEntities(form, record).map((c) => [c.create, c.update, c.base]);
        expect(read(forms.new, asks(made, ' update="1" baseVersion="4"'))).toEqual([]);
        expect(read(forms.new, asks(made, ' create="1" update="1" baseVersion="4"'))).toEqual([
            [true, false, 0],
        ]);
        expect(read(forms.change, asks(visited, ' create="1"'))).toEqual([]);
        expect(read(forms.change, asks(visited, ' create="1" update="1"'))).toEqual([[false, true, 1]]);
        // Whether it happens this time is for the record to say.
        const both = forms.change.replace('update="1"', 'create="" update=""');
        expect(read(both, asks(visited, ' create="1" update=""'))).toEqual([[true, false, 0]]);
        expect(read(both, asks(visited, ' create="" update="1"'))).toEqual([[false, true, 1]]);
    });

    it('is read for every part of a form that describes a row', () => {
        const xform = `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
                xmlns:entities="http://www.opendatakit.org/xforms/entities"><h:head><model>
            <instance><data id="many"><house><name/><person><name/><meta><entity dataset="people" id=""
                create="1"><label/></entity></meta></person><meta><entity dataset="houses" id="" create="1">
                <label/></entity></meta></house><meta><instanceID/></meta></data></instance>
            <bind nodeset="/data/house/name" entities:saveto="address"/>
            <bind nodeset="/data/house/person/name" entities:saveto="full_name"/>
        </model></h:head></h:html>`;
        const entity = (list: string, id: string) =>
            `<meta><entity dataset="${list}" id="${id}" create="1"><label>${id}</label></entity></meta>`;
        const person = (name: string) => `<person><name>${name}</name>${entity('people', name)}</person>`;
        const record = `<data id="many"><house><name>Road 1</name>${person('ana')}${person('bela')}${entity('houses', 'one')}</house>
            <house><name/>${person('chitra')}${entity('houses', 'two')}</house><meta/></data>`;
        expect(readEntities(xform, record).map((e) => [e.list, e.row, e.values])).toEqual([
            ['houses', 'one', { address: 'Road 1' }],
            ['houses', 'two', { address: '' }],
            ['people', 'ana', { full_name: 'ana' }],
            ['people', 'bela', { full_name: 'bela' }],
            ['people', 'chitra', { full_name: 'chitra' }],
        ]);
    });
});
