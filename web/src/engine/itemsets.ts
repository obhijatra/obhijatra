// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { childElements, firstChild, XFORMS } from './xml';
import {
    mapExpression,
    parseExpression,
    plainPath,
    quote,
    resolvePath,
    writeExpression,
    type Expression,
} from './xpath';

/**
 * Choice lists kept in files, asked for in the two ways the browser engine does not know: the `search(…)`
 * appearance and `select_one_external`. Both are written here as an ordinary list from a file.
 */

interface SearchCall {
    readonly file: string;
    /** Which rows, or empty for all of them. */
    readonly conditions: string;
}

/** The arguments of `search(…)`, with their paths written in full because they are moved into another list. */
function readCall(text: string, ref: string): string[] | null {
    try {
        const call = parseExpression(text);
        if (call.kind !== 'call' || call.name !== 'search') return null;
        const inFull = call.args.map((arg) =>
            mapExpression(arg, (e) => {
                const path = plainPath(e);
                return path === null ? e : parseExpression(resolvePath(ref, path));
            }),
        );
        return inFull.map(writeExpression);
    } catch {
        return null;
    }
}

/** The words within quotes, or null when the argument is not a plain literal. */
function literal(argument: string | undefined): string | null {
    return /^(['"])(.*)\1$/.exec(argument ?? '')?.[2] ?? null;
}

/** Capital letters are no different in ODK Collect's search, except for `matches`. */
function small(text: string): string {
    return `translate(${text}, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')`;
}

const MATCHES: Record<string, (column: string, value: string) => string> = {
    matches: (c, v) => `${c} = ${v}`,
    contains: (c, v) => `contains(${small(c)}, ${small(v)})`,
    startswith: (c, v) => `starts-with(${small(c)}, ${small(v)})`,
    endswith: (c, v) => `ends-with(${small(c)}, ${small(v)})`,
};

export const COLUMN = /^[\p{L}_][\p{L}\p{N}\p{M}_.-]*$/u;

/** Reads `search('fruits', 'contains', 'name', /data/typed, 'kind', /data/kind)` of the question at `ref`. */
function readSearch(text: string, ref: string): SearchCall | null {
    const args = readCall(text, ref);
    const file = literal(args?.[0]);
    if (!args || !file) return null;
    if (args.length === 1) return { file, conditions: '' };
    const match = MATCHES[literal(args[1])?.toLowerCase() ?? ''];
    const columns = (literal(args[2]) ?? '').split(/[\s,]+/).filter((c) => COLUMN.test(c));
    if (!match || columns.length === 0 || !args[3]) return null;
    const rule = columns.map((c) => match(c, args[3] as string)).join(' or ');
    if (args.length === 4) return { file, conditions: rule };
    const column = literal(args[4]);
    if (!column || !COLUMN.test(column) || !args[5]) return null;
    return { file, conditions: `(${rule}) and ${column} = ${args[5]}` };
}

/** The name of the file, without `.csv`, that `search(…)` asks; null when it is written in another way. */
export const fileOfSearch = (text: string, ref: string): string | null =>
    readSearch(text, ref)?.file.replace(/\.csv$/i, '') ?? null;

function addFile(model: Element, id: string, file: string): void {
    if (childElements(model, 'instance').some((i) => i.getAttribute('id') === id)) return;
    const instance = model.ownerDocument.createElementNS(XFORMS, 'instance');
    instance.setAttribute('id', id);
    instance.setAttribute('src', `jr://file-csv/${encodeURIComponent(file)}`);
    firstChild(model, 'instance')?.after(instance);
}

type Row = readonly [value: string, label: string];

/** A CSV file with choices that are written in the form around its rows. */
export interface MixedList {
    readonly file: string;
    readonly value: string;
    readonly label: string;
    readonly before: readonly Row[];
    readonly after: readonly Row[];
}

const DELIMITERS = [',', ';', '\t', '|'];

/** The column names of a CSV file. Quoted names may hold the delimiter and `""`. */
function columnsIn(header: string): { delimiter: string; columns: string[] } {
    const outside = header.replace(/"(?:[^"]|"")*"/g, '');
    const count = (d: string) => outside.split(d).length;
    const delimiter = DELIMITERS.reduce((best, d) => (count(d) > count(best) ? d : best));
    const cells = header.matchAll(
        new RegExp(`(?:^|\\${delimiter})(?:"((?:[^"]|"")*)"|([^\\${delimiter}]*))`, 'g'),
    );
    const columns = Array.from(cells, ([, quoted, plain]) => quoted?.replaceAll('""', '"') ?? plain ?? '');
    return { delimiter, columns };
}

export function mixList(csv: string, list: MixedList): string {
    const [, header = '', rest = ''] = /^([^\r\n]*)[\r\n]*([\s\S]*?)[\r\n]*$/.exec(csv) ?? [];
    const { delimiter, columns } = columnsIn(header);
    const line = ([value, label]: Row) =>
        columns
            .map((c) => (c === list.value ? value : c === list.label ? label : ''))
            .map((cell) => `"${cell.replaceAll('"', '""')}"`)
            .join(delimiter);
    return [header, ...list.before.map(line), rest, ...list.after.map(line)].filter(Boolean).join('\n');
}

/** The file of every `select_one_external` list of a form. */
export const EXTERNAL_LISTS = 'itemsets.csv';

/**
 * With translations that file has `label::English (en)` and so on instead of `label`. The engine takes the words
 * from one column only, so that is the one of the form's own language.
 */
export function withOneLabel(csv: string, language: string): string {
    const [header = ''] = /^[^\r\n]*/.exec(csv) ?? [];
    const { columns } = columnsIn(header);
    const labels = columns.filter((c) => c.startsWith('label::'));
    if (columns.includes('label') || labels.length === 0) return csv;
    const own = labels.find((c) => c.slice('label::'.length).trim() === language) ?? (labels[0] as string);
    return header.replace(own, 'label') + csv.slice(header.length);
}

function itemset(doc: Document, nodeset: string, value: string, label: string): Element {
    const set = doc.createElementNS(XFORMS, 'itemset');
    set.setAttribute('nodeset', nodeset);
    for (const [name, column] of [
        ['value', value],
        ['label', label],
    ] as const) {
        const child = doc.createElementNS(XFORMS, name);
        child.setAttribute('ref', column);
        set.append(child);
    }
    return set;
}

/** The column of a list in the form that says which text belongs to a choice. */
export const ITEXT_ID = 'itextId';

const TEXT_REFERENCE = /jr:itext\(\s*(['"])(.*?)\1\s*\)/;

/**
 * Choices that are written within the question become a list of the form, as pyxform writes them now, so that what
 * is done for lists holds for them too. Left as they are when their words are not all plain or all texts by ID.
 */
export function takeItems(control: Element, model: Element): void {
    const items = childElements(control, 'item');
    const labels = items.map((i) => firstChild(i, 'label'));
    const ids = labels.map((l) => TEXT_REFERENCE.exec(l?.getAttribute('ref') ?? '')?.[2]);
    const byId = ids.every((id) => id !== undefined);
    const isPlain = labels.every((l) => l !== null && !l.hasAttribute('ref') && l.children.length === 0);
    if (items.length === 0 || (!byId && !isPlain)) return;
    const make = (name: string, ...inside: (Element | string)[]) => {
        const element = model.ownerDocument.createElementNS(XFORMS, name);
        element.append(...inside);
        return element;
    };
    const rows = items.map((item, i) => {
        const value = make('name', firstChild(item, 'value')?.textContent?.trim() ?? '');
        const words = ids[i] ?? labels[i]?.textContent?.trim() ?? '';
        return make('item', value, make(byId ? ITEXT_ID : 'label', words));
    });
    const list = make('instance', make('root', ...rows));
    const id = `choices of ${control.getAttribute('ref')?.trim() ?? ''}`;
    list.setAttribute('id', id);
    childElements(model, 'instance').at(-1)?.after(list);
    const nodeset = `instance(${quote(id)})/root/item`;
    const label = byId ? `jr:itext(${ITEXT_ID})` : 'label';
    items[0]?.replaceWith(itemset(control.ownerDocument, nodeset, 'name', label));
    for (const item of items) item.remove();
}

/** One list of several in a file, as `takeQuery` tells them apart. */
function picksList(step: string | Expression): boolean {
    return typeof step === 'object' && /^list_name\s*=/.test(writeExpression(step));
}

/** `instance('a')/root/item[b = 1]` in `randomize(instance('a')/root/item[b = 1])`, and `../a` in `(../a)`. */
function listIn(nodeset: string): Extract<Expression, { kind: 'path' }> | null {
    const expression = parseExpression(nodeset);
    const list = expression.kind === 'call' ? expression.args[0] : expression;
    if (list?.kind === 'brackets') return listIn(writeExpression(list.inside));
    return list?.kind === 'path' ? list : null;
}

/** The ID of the list that the choices of a question come from, as in `instance('a')/root/item`. */
export function instanceOf(nodeset: string): string | null {
    try {
        const head = listIn(nodeset)?.head;
        const isList = head?.kind === 'call' && head.name === 'instance' && head.args.length === 1;
        return isList ? literal(writeExpression(head.args[0]!)) : null;
    } catch {
        return null;
    }
}

/** The conditions of a filter that have to hold all together. */
function allOf(e: Expression): Expression[] {
    if (e.kind === 'brackets') return allOf(e.inside);
    return e.kind === 'binary' && e.operator === 'and' ? [...allOf(e.left), ...allOf(e.right)] : [e];
}

/** Whether this is an answer in the record, and not a column of the list. */
function isAnswer(e: Expression): boolean {
    if (e.kind !== 'path') return false;
    return e.head ? e.head.kind === 'call' && e.head.name === 'current' : e.steps[0] === '/';
}

function readsAnswer(e: Expression): boolean {
    let reads = false;
    mapExpression(e, (part) => {
        reads ||= isAnswer(part);
        return part;
    });
    return reads;
}

/**
 * The paths of the answers that every choice of a list has to equal, as in `village = /data/village`. When such an
 * answer becomes another one, no earlier choice is right any longer. Other filters do not say so for certain: what
 * is "not chosen yet in another entry" changes with the choice itself.
 */
export function narrowedBy(nodeset: string): string[] {
    const filters = (listIn(nodeset)?.steps ?? []).filter((s) => typeof s !== 'string');
    return filters.flatMap(allOf).flatMap((e) => {
        if (e.kind !== 'binary' || e.operator !== '=') return [];
        const [answer, other] = isAnswer(e.left) ? [e.left, e.right] : [e.right, e.left];
        return isAnswer(answer) && !readsAnswer(other) ? [writeExpression(answer)] : [];
    });
}

/** The list of a question without what narrows it down. */
export function wholeList(nodeset: string): string {
    const list = listIn(nodeset);
    if (!list) return nodeset;
    return writeExpression({
        ...list,
        steps: list.steps.filter((s) => typeof s === 'string' || picksList(s)),
    });
}

/** The first words of a label, in the language the form opens in. */
function wordsOf(item: Element, name: string, model: Element): string {
    const element = firstChild(item, name);
    if (!element) return '';
    const id = TEXT_REFERENCE.exec(element.getAttribute('ref') ?? '')?.[2];
    if (id === undefined) return element.textContent?.trim() ?? '';
    const all = Array.from(model.getElementsByTagNameNS(XFORMS, 'translation'));
    const language = all.find((t) => t.hasAttribute('default')) ?? all[0];
    const text = language && childElements(language, 'text').find((t) => t.getAttribute('id') === id);
    const plain = text && childElements(text, 'value').find((v) => !v.hasAttribute('form'));
    return plain?.textContent?.trim() ?? '';
}

/**
 * Fills a question's choices from the file its `search(…)` appearance names. In such a form the choice with a
 * word as its value names the columns to use, and those with a whole number are choices of their own, such as
 * "other" beside a list of villages. False when it is written in a way that is not supported.
 */
export function takeSearch(
    control: Element,
    model: Element,
    search: string,
    mixed: Map<string, MixedList>,
): boolean {
    const ref = control.getAttribute('ref')?.trim() ?? '';
    const call = readSearch(search, ref);
    const items = childElements(control, 'item');
    const rows = items.map((i): Row => [wordsOf(i, 'value', model), wordsOf(i, 'label', model)]);
    const isOwn = ([value]: Row) => /^-?\d+$/.test(value);
    const at = rows.findIndex((r) => !isOwn(r));
    const columns = rows[at];
    if (!call || !columns || rows.filter((r) => !isOwn(r)).length > 1) return false;
    const [value, names] = columns;
    if (!COLUMN.test(value)) return false;
    const named = names.split(/[\s,]+/)[0] ?? '';
    const label = COLUMN.test(named) ? named : value;

    const id = call.file.replace(/\.csv$/i, '');
    const own = rows.filter(isOwn);
    const list = own.length === 0 ? id : `${id}+${ref.replaceAll('/', '.')}`;
    if (own.length > 0) {
        const around = { before: rows.slice(0, at), after: rows.slice(at + 1) };
        mixed.set(`${list}.csv`, { file: `${id}.csv`, value, label, ...around });
    }
    addFile(model, list, `${list}.csv`);
    const always = own.map(([v]) => `${value} = ${quote(v)}`).join(' or ');
    const conditions =
        call.conditions && always
            ? `[(${always}) or (${call.conditions})]`
            : call.conditions && `[${call.conditions}]`;
    const nodeset = `instance(${quote(list)})/root/item${conditions}`;
    items[at]?.replaceWith(itemset(control.ownerDocument, nodeset, value, label));
    for (const item of items) item.remove();
    return true;
}

/**
 * `select_one_external` is written as a text question with a query over the form's `itemsets.csv`, where every
 * list is told apart by the column `list_name`. False when the query is not written so.
 */
export function takeQuery(input: Element, model: Element, query: string): boolean {
    const found = /^\s*instance\(\s*(['"])(.*?)\1\s*\)\/root\/item([\s\S]*)$/.exec(query);
    if (!found) return false;
    const [, , list = '', conditions = ''] = found;
    const doc = input.ownerDocument;
    const select = doc.createElementNS(XFORMS, 'select1');
    for (const a of Array.from(input.attributes))
        if (a.name !== 'query') select.setAttributeNodeNS(a.cloneNode() as Attr);
    select.append(...Array.from(input.childNodes));
    const own = childElements(model, 'instance').some((i) => i.getAttribute('id') === list);
    if (!own) addFile(model, 'itemsets', EXTERNAL_LISTS);
    const source = own
        ? query.trim()
        : `instance('itemsets')/root/item[list_name = ${quote(list)}]${conditions}`;
    select.append(itemset(doc, source, 'name', 'label'));
    input.replaceWith(select);
    return true;
}
