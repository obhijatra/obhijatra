// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ApiError } from '@/lib/api/client';
import type { ExportIn } from '@/lib/api/types.gen';
import { toIso, today } from '@/ui/use/dates';
import { answersTo, isEmpty } from '../answers';
import type { Shape } from '../shape';
import { sortOf } from '../shape';
import { d } from '../words';
import type { Opened } from './find';
import type { OpenedForm } from './form';
import { CsvFiles, Workbook } from './sheets';
import { Names, plainName, rowsOf, tablesOf } from './tables';
import { ZipFile } from './zip';

// Exports of an end-to-end encrypted form. The server cannot make them, so they are made here from
// the opened records, with the same files and columns.

/** The kinds of file that can be made here. */
export const MADE_HERE = ['xlsx', 'csv', 'media'];

export interface Making {
    asked: ExportIn;
    /** What the form is called for machines: the beginning of the name of the file. */
    name: string;
    signal: AbortSignal;
    progress(done: number, of: number): void;
}

/** Lets the page draw and take clicks between two parts of the work. */
const breathe = () => new Promise((go) => setTimeout(go));

export async function makeExport(
    form: OpenedForm,
    shape: Shape,
    making: Making,
): Promise<{ file: Blob; name: string }> {
    const { asked } = making;
    const records = await form.all(asked.records);
    const base = plainName(making.name, 'records');
    const name = `${base}-${toIso(today())}`;
    if (asked.format === 'media') {
        const file = await mediaFile(form, shape, records, making);
        return { file, name: `${name}-media.zip` };
    }
    const tables = tablesOf(shape, asked, base);
    const csv = asked.format === 'csv';
    const sheets = csv ? new CsvFiles(tables, asked.bom ?? false) : new Workbook(tables, d('export_cut'));
    for (const [i, record] of records.entries()) {
        if (i % 200 === 0) {
            making.progress(i, records.length);
            await breathe();
            making.signal.throwIfAborted();
        }
        rowsOf(tables[0]!, record, (table, cells) => sheets.row(table, cells));
    }
    const ending = csv ? (tables.length > 1 ? '-csv.zip' : '.csv') : '.xlsx';
    return { file: await sheets.end(), name: name + ending };
}

/** A name that every system can unpack and that cannot lead out of its folder. */
const entryName = (name: string) =>
    name.replace(/[\p{Cc}/\\:*?"<>|]/gu, '_').replace(/^\.+|[ .]+$/g, '') || 'file';

/** A ZIP with one folder for each record, named by its ID as in the first column of a table. */
async function mediaFile(
    form: OpenedForm,
    shape: Shape,
    records: readonly Opened[],
    { asked, signal, progress }: Making,
): Promise<Blob> {
    const questions = shape.fields.filter(
        (f) =>
            sortOf(f) === 'file' &&
            asked.fields?.some((path) => f.path === path || f.path.startsWith(`${path}/`)),
    );
    const zip = new ZipFile();
    const lost: string[] = [];
    for (const [i, { row, data }] of records.entries()) {
        progress(i, records.length);
        if (!data || !(row.files || row.files_missing)) continue;
        const chosen = asked.fields?.length
            ? new Set(questions.flatMap((f) => answersTo(shape, data, f.path)).filter((v) => !isEmpty(v)))
            : null;
        const names = new Names();
        for (const { name, read } of await form.files(row.id, signal)) {
            if (chosen && !chosen.has(name)) continue;
            const path = `${row.id}/${names.take(entryName(name))}`;
            try {
                zip.add(path, await read());
            } catch (e) {
                // Said openly, rather than leaving somebody to find out later.
                if (!(e instanceof ApiError) || e.code !== 'not_found') throw e;
                lost.push(path);
            }
        }
    }
    if (lost.length) zip.text('missing-files.txt')(`${d('export_lost')}\n${lost.join('\n')}\n`, true);
    return zip.end();
}
