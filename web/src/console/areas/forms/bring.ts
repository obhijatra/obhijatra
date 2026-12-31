// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { XlsFormConverter } from '@/converter';
import type { Change, ConvertResult, LoadProgress, Problem, Workbook } from '@/converter/types';
import { composed } from '@/lib/search';
import { setSetting, settingOf } from '../builder/model/settings';
import { sheetOf, workbookOf } from './csv';

// From the files somebody chooses to a form that can be saved: a spreadsheet is converted here in the
// browser, an XForm is taken as it is.

/** What the chosen files are not, or why nothing could be made of them. The code names the wording. */
export class BringError extends Error {
    override readonly name = 'BringError';

    constructor(
        readonly code: 'no_form' | 'two_forms' | 'not_utf8',
        readonly names = '',
    ) {
        super(`${code}: ${names}`);
    }
}

type FormFile =
    | { kind: 'workbook'; file: File }
    | { kind: 'sheets'; book: string; files: File[] }
    | { kind: 'xform'; file: File };

/** The chosen files, sorted into the form and what goes with it. */
export interface Chosen {
    form: FormFile;
    others: File[];
}

const SPREADSHEET = /\.(xlsx|xlsm|xls|xlsb|ods)$/i;

/** Finds the form among the files. Everything else is a picture, a sound or a list that it uses. */
export async function sortFiles(files: readonly File[]): Promise<Chosen> {
    const books = files.filter((x) => SPREADSHEET.test(x.name));
    const xforms: File[] = [];
    for (const x of files) if (/\.(xml|xhtml)$/i.test(x.name) && (await isXForm(x))) xforms.push(x);
    const forms = [...books, ...xforms];
    if (forms.length > 1) throw new BringError('two_forms', forms.map((x) => x.name).join(', '));
    const one = forms[0];
    if (one)
        return {
            form: { kind: books.length ? 'workbook' : 'xform', file: one },
            others: files.filter((x) => x !== one),
        };
    // Without a workbook, "survey.csv" is one sheet of the form and the files named like it the others.
    const sheets = files.filter((x) => sheetOf(x.name));
    const surveys = sheets.filter((x) => sheetOf(x.name)!.role === 'survey');
    if (surveys.length > 1) throw new BringError('two_forms', surveys.map((x) => x.name).join(', '));
    if (!surveys.length) throw new BringError('no_form', files.map((x) => x.name).join(', '));
    const book = sheetOf(surveys[0]!.name)!.book;
    return {
        form: { kind: 'sheets', book: book || 'form', files: sheets },
        others: files.filter((x) => !sheets.includes(x)),
    };
}

/** An XForm is a web page to the letter; lists and maps in XML are not. */
const isXForm = async (file: File): Promise<boolean> =>
    /<([\w-]+:)?html[\s>]/.test(await file.slice(0, 4096).text());

/** What is already known about the form that gets a new version. */
export interface Known {
    /** The versions that were published, newest first. */
    versions: readonly string[];
}

/** A form that can be saved, or what is wrong with it. */
export interface Brought {
    /** Null when the spreadsheet has mistakes that must be corrected first. */
    xform: string | null;
    source: { name: string; data: Blob } | null;
    workbook: Workbook | null;
    /** The file of long lists that the converter makes itself. */
    itemsets: string | null;
    errors: Problem[];
    notes: Note[];
    formId: string;
    /** The workbook has mistakes. The XForm is another one, without them, and nobody can publish the draft. */
    unfinished?: boolean;
}

/**
 * What a person should know about the converted form. It is kept with the draft as the converter gave
 * it and not as a sentence, because the next reader may use the other language.
 */
export type Note = Problem | Change | Renumbered;

/** The spreadsheet had a version that is published already, so the draft got another. */
export interface Renumbered {
    renumbered: string;
}

/** Makes a form of the file. Rejects with a BringError or a ConverterLoadError. */
export async function bring(
    form: FormFile,
    known: Known,
    onProgress: (p: LoadProgress | 'convert') => void,
): Promise<Brought> {
    if (form.kind === 'xform') {
        // As the server will keep it, so that its ID and the files it names can be compared.
        const xform = composed(withLetters(await textOf(form.file)));
        return { ...NOTHING, xform, formId: formIdIn(xform) };
    }
    const input = form.kind === 'workbook' ? form.file : await joined(form.book, form.files);
    const tool = await converter();
    await tool.load(onProgress);
    onProgress('convert');
    const first = await tool.convert(input, { previousVersion: newest(known.versions) });
    const again = await withFreeVersion(tool, first, known.versions);
    const result = again ?? first;
    const source =
        form.kind === 'workbook'
            ? { name: form.file.name, data: form.file as Blob }
            : result.ok
              ? { name: `${form.book}.xlsx`, data: await written(tool, result.workbook!) }
              : null;
    return { ...broughtFrom(result, again && first.settings!.version), source };
}

/**
 * Makes a form of a workbook on the screen. The workbook itself stays as it is. `files` are the names of those that
 * go with the form, to find out what is missing. Rejects with a ConverterLoadError.
 */
export async function make(book: Workbook, known: Known, files?: readonly string[]): Promise<Brought> {
    const tool = await converter();
    const taken = settingOf(book, 'version');
    const renumber = known.versions.includes(taken);
    const result = await tool.convert(renumber ? withoutVersion(book) : book, {
        previousVersion: newest(known.versions),
        ...(files && { files: [...files] }),
    });
    return { ...broughtFrom(result, renumber ? taken : null), workbook: book };
}

/** Fetches and starts the converter. Rejects with a ConverterLoadError. */
export async function startConverter(onProgress: (p: LoadProgress) => void): Promise<void> {
    await (await converter()).load(onProgress);
}

/** A workbook as a file for Excel. */
export const spreadsheetOf = async (book: Workbook): Promise<Blob> => written(await converter(), book);

/** `renumbered` is the version that the workbook names, when the form got another. */
const broughtFrom = (result: ConvertResult, renumbered: string | null): Brought => ({
    xform: result.ok ? result.xform : null,
    source: null,
    workbook: result.workbook,
    itemsets: result.itemsets ?? null,
    errors: result.problems,
    notes: [...(renumbered && result.ok ? [{ renumbered }] : []), ...result.warnings, ...result.changes],
    formId: result.settings?.formId ?? '',
});

const NOTHING: Brought = {
    xform: null,
    source: null,
    workbook: null,
    itemsets: null,
    errors: [],
    notes: [],
    formId: '',
};

/** A code of a letter in XML. The first three only pass over what holds codes as text: comments, CDATA and instructions. */
const CODE =
    /<!--[^]*?(?:-->|$)|<!\[CDATA\[[^]*?(?:\]\]>|$)|<\?[^]*?(?:\?>|$)|&#(?:x([\dA-Fa-f]{1,8})|(\d{1,10}));/g;

/** The encoding that a file names, unless it is the one in which it is kept. */
const ENCODING = /^(\s*<\?xml\s[^>]*?\sencoding\s*=\s*["'])(?!utf-8["'])[^"'>]*/i;

/**
 * XML in which the letters that stood as numbers, such as &#x9DF;, are written as themselves. All others need their
 * code: signs of XML itself, halves of a pair, and a stroke that composing would melt into the > before it.
 */
export const withLetters = (xml: string): string =>
    xml.replace(ENCODING, '$1UTF-8').replace(CODE, (written, hex?: string, decimal?: string) => {
        const code = hex ? parseInt(hex, 16) : Number(decimal ?? 0);
        const stays = code < 0x80 || code > 0x10ffff || code === 0x338 || (code >= 0xd800 && code < 0xe000);
        return stays ? written : String.fromCodePoint(code);
    });

/** The form ID of an XForm, or nothing when it cannot be read; the server says what is wrong with it. */
export function formIdIn(xform: string): string {
    const model = new DOMParser()
        .parseFromString(xform, 'application/xml')
        .getElementsByTagNameNS('*', 'instance');
    return model[0]?.firstElementChild?.getAttribute('id') ?? '';
}

let running: XlsFormConverter | undefined;

/** One converter serves all pages of the area, because it takes seconds to start. */
async function converter(): Promise<XlsFormConverter> {
    const { XlsFormConverter: Converter } = await import('@/converter');
    return (running ??= new Converter());
}

/** Gives the converter's memory back, about 100 MB, when nobody needs it for now. */
export function stopConverter(): void {
    running?.close();
    running = undefined;
}

let users = 0;
let stopping: ReturnType<typeof setTimeout> | undefined;
/** So long, in ms, it waits for the next page: from changing a form people often go on to publish it. */
const LINGER = 60_000;

/** Keeps the converter for one page. What it returns gives it back; some time after the last one it stops. */
export function holdConverter(): () => void {
    users++;
    clearTimeout(stopping);
    let held = true;
    return () => {
        if (held && --users === 0) stopping = setTimeout(stopConverter, LINGER);
        held = false;
    };
}

/**
 * People forget to raise the version in the spreadsheet, and a version that was published cannot be
 * published again. The converter then gives the form a new one, as it does when the cell is empty.
 */
async function withFreeVersion(
    tool: XlsFormConverter,
    result: ConvertResult,
    versions: readonly string[],
): Promise<ConvertResult | null> {
    const { workbook, settings } = result;
    if (!result.ok || !workbook || !settings || !versions.includes(settings.version)) return null;
    if (!settingOf(workbook, 'version')) return null;
    const next = await tool.convert(withoutVersion(workbook), { previousVersion: newest(versions) });
    return next.ok ? next : null;
}

const withoutVersion = (book: Workbook): Workbook => setSetting(book, 'version', '');

/** The highest version made of a date and a number, or the one published last. */
export function newest(versions: readonly string[]): string {
    const dated = versions.filter((v) => /^\d{10}$/.test(v)).sort();
    return dated.at(-1) ?? versions[0] ?? '';
}

async function joined(book: string, files: readonly File[]): Promise<Workbook> {
    const sheets = await Promise.all(
        files.map(async (x) => ({ role: sheetOf(x.name)!.role, text: await textOf(x) })),
    );
    return workbookOf(book, sheets);
}

const written = async (tool: XlsFormConverter, workbook: Workbook): Promise<Blob> =>
    new Blob([(await tool.writeWorkbook(workbook)) as Uint8Array<ArrayBuffer>], {
        type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    });

/** Bangla saved in an older encoding would arrive as nonsense, and nobody would see it before the field. */
async function textOf(file: File): Promise<string> {
    try {
        return new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer());
    } catch {
        throw new BringError('not_utf8', file.name);
    }
}
