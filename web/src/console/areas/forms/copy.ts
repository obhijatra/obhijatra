// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import type { Attempt } from '@/lib/api/attempt';
import { call, send } from '@/lib/api/client';
import type { FormOut, FormVersionDetail } from '@/lib/api/types.gen';
import { nameFrom } from '../builder/model/names';
import { setSetting } from '../builder/model/settings';
import { type Brought, formIdIn } from './bring';
import { partOf } from './parts';
import { type Attached, attachedTo, createForm, ITEMSETS } from './save';

// New forms that nobody brings as a file: an empty one for the form builder, and copies.

/** How a new form is called. The ID stays the same when the answer to the first try got lost. */
export interface Naming {
    title: string;
    formId: string;
}

/** A form ID that no form of the project has: "visit_2" beside "visit". */
export async function freeId(project: string, wish: string): Promise<string> {
    const forms = await call('GET /api/v1/projects/{project}/forms', { path: { project } });
    const taken = new Set(forms.map((x) => x.xml_form_id.toLowerCase()));
    if (!taken.has(wish.toLowerCase())) return wish;
    const stem = wish.replace(/_\d+$/, '');
    let n = 2;
    while (taken.has(`${stem}_${n}`.toLowerCase())) n++;
    return `${stem}_${n}`;
}

/** The form ID for a title that somebody has typed. */
export const idFor = (project: string, title: string): Promise<string> =>
    freeId(project, nameFrom(title, new Set(), 'form'));

/** A form without questions. It notes only when somebody began and finished. */
export const emptyBook = ({ title, formId }: Naming): Workbook => ({
    schema: 'obhijatra-workbook/1',
    sheets: [
        {
            name: 'survey',
            role: 'survey',
            columns: ['type', 'name', 'label'].map((header) => ({ header })),
            rows: [{ cells: ['start', 'start'] }, { cells: ['end', 'end'] }],
        },
        {
            name: 'choices',
            role: 'choices',
            columns: ['list_name', 'name', 'label'].map((header) => ({ header })),
            rows: [],
        },
        {
            name: 'settings',
            role: 'settings',
            columns: ['form_title', 'form_id'].map((header) => ({ header })),
            rows: [{ cells: [title, formId] }],
        },
    ],
});

const renamed = (book: Workbook, { title, formId }: Naming): Workbook =>
    setSetting(setSetting(book, 'form_id', formId), 'form_title', title);

/**
 * The same form as devices read it. It opens and asks nothing: the place of the XForm until the converter has made one
 * of the workbook. The builder does that as soon as it is open, so nobody waits for the converter before that.
 */
export function emptyXForm({ title, formId }: Naming, now = new Date()): string {
    const day = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, '0'));
    const time = (name: string) =>
        `<bind nodeset="/data/${name}" jr:preload="timestamp" type="dateTime" jr:preloadParams="${name}"/>`;
    return (
        '<?xml version="1.0"?><h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"' +
        ' xmlns:jr="http://openrosa.org/javarosa"><h:head><h:title>' +
        `${inXML(title)}</h:title><model><instance><data id="${inXML(formId)}" version="${day.join('')}01">` +
        `<start/><end/><meta><instanceID/></meta></data></instance>${time('start')}${time('end')}` +
        '<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>' +
        '</model></h:head><h:body/></h:html>'
    );
}

const NOTHING = { source: null, itemsets: null, errors: [], notes: [] };

/**
 * Makes a new form of a workbook, to go on with on the screen. It begins unfinished, and the builder has it converted
 * once it is open: on a slow line that can take minutes, and nobody waits for it here.
 */
export const createFrom = (
    project: string,
    book: Workbook,
    naming: Naming,
    files: readonly Attached[],
    attempt: Attempt,
): Promise<FormOut> =>
    createForm(
        project,
        {
            ...NOTHING,
            xform: emptyXForm(naming),
            workbook: renamed(book, naming),
            formId: naming.formId,
            unfinished: true,
        },
        files,
        attempt,
        naming.title,
    );

/** Makes a form without questions. */
export const createEmpty = (project: string, naming: Naming, attempt: Attempt): Promise<FormOut> =>
    createFrom(project, emptyBook(naming), naming, [], attempt);

/** Makes a new form like a version or a draft of another one. */
export async function copyVersion(
    form: FormOut,
    detail: FormVersionDetail,
    naming: Naming,
    attempt: Attempt,
): Promise<FormOut> {
    const part = async (name: string) => send('GET', partOf(form.id, detail.version.id, name));
    const files = attachedTo(detail).filter((x) => !detail.has_workbook || x.name !== ITEMSETS);
    if (detail.has_workbook) {
        const book = (await (await part('workbook')).json()) as Workbook;
        return createFrom(form.project, book, naming, files, attempt);
    }
    const xform = renamedXForm(await (await part('xform')).text(), naming);
    const brought: Brought = { ...NOTHING, xform, workbook: null, formId: naming.formId };
    return createForm(form.project, brought, files, attempt, naming.title);
}

const inXML = (text: string): string => text.replace(/[&<>"']/g, (sign) => `&#${sign.charCodeAt(0)};`);

/** A finished XForm under another ID and title. Everything else stays to the letter. */
export function renamedXForm(xform: string, { title, formId }: Naming): string {
    const first = (text: string, place: RegExp, put: string) => {
        let done = false;
        return text.replace(place, (found: string, before?: string) => {
            if (done || before === undefined) return found;
            done = true;
            return before + put;
        });
    };
    // Each passes over comments. The element inside the first <instance> carries the ID.
    const id =
        /<!--[^]*?-->|(<(?:[\w-]+:)?instance\b[^>]*>(?:\s|<!--[^]*?-->)*<[^>!]*?\sid\s*=\s*)(?:"[^"]*"|'[^']*')/g;
    const next = first(
        first(xform, id, `"${inXML(formId)}"`),
        /<!--[^]*?-->|(<(?:[\w-]+:)?title\b[^>]*>)[^<]*(?=<\/)/g,
        inXML(title),
    );
    if (formIdIn(next) === formId) return next;
    throw new Error('The form ID was not found');
}
