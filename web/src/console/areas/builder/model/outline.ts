// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, Workbook } from '@/converter/types';
import { newest } from './newest';
import { idOf, sheetOf, valueOf } from './sheets';

// The questions, groups and repeats of a form as a tree, read from the rows of the sheet "survey". It is worked out
// anew from the rows and never changed itself.

/**
 * question: one row; group, repeat: from "begin" to "end" with what is between; block: several rows of another
 * program that belong together and are kept as they are; stray: an "end" that ends nothing.
 */
export type Kind = 'question' | 'group' | 'repeat' | 'block' | 'stray';

export interface Item {
    /** The number of its row, see idOf(). */
    id: number;
    kind: Kind;
    /** Its place in the rows of the sheet, counted from 0; `last` is the row of its end, or its own. */
    row: number;
    last: number;
    /** False for a group that nobody has ended. */
    closed: boolean;
    /** The type as ODK writes it: "select_one", "integer", "begin_group". Of an unknown one, what stands there. */
    type: string;
    /** The list of choices, or the file or question they come from. */
    list: string;
    /** "or_other": people can write in another answer. */
    other: boolean;
    name: string;
    disabled: boolean;
    parent: Item | null;
    /** 0 for what stands in no group. */
    depth: number;
    children: Item[];
}

export interface Outline {
    items: readonly Item[];
    /** All of them, in the order of the sheet. */
    all: readonly Item[];
    byId: ReadonlyMap<number, Item>;
    /** By name; several where groups of repeats use a name twice. */
    byName: ReadonlyMap<string, readonly Item[]>;
}

const SELECTS: Record<string, string> = {
    'add select one prompt using': 'select_one',
    'select one from': 'select_one',
    select1: 'select_one',
    select_one: 'select_one',
    'select one': 'select_one',
    'add select multiple prompt using': 'select_multiple',
    'select all that apply from': 'select_multiple',
    'select all that apply': 'select_multiple',
    select_multiple: 'select_multiple',
    select_one_from_file: 'select_one_from_file',
    select_multiple_from_file: 'select_multiple_from_file',
    'select one from file': 'select_one_from_file',
    'select multiple from file': 'select_multiple_from_file',
    select_one_external: 'select_one_external',
    rank: 'rank',
};
const SELECT = new RegExp(
    `^(${Object.keys(SELECTS)
        .sort((a, b) => b.length - a.length)
        .join('|')})\\s+(\\S+)(?:\\s+(or specify other|or_other|or other))?$`,
);
/**
 * With a space in the name, which the converter does not take: the question is still one with choices, so that people
 * can put it right. Only as it is written in spreadsheets; "select one of these" can be a sentence that was pasted.
 */
const SPACED =
    /^(select_(?:one|multiple)(?:_from_file)?|select (?:one|multiple) from file)\s+(\S.*?)(?:\s+(or specify other|or_other|or other))?$/;
const BEGIN = /^begin(?:\s|_)(group|lgroup|repeat|loop|looped group)(?:\s+(?:over\s+)?(\S+))?$/;
const END = /^end(?:\s|_)(group|lgroup|repeat|loop|looped group)$/;
const BLOCK = /^(begin|end)[ _](score|rank|kobomatrix)$/;
/** Older names for a type of question that the converter still takes, separated by commas. */
const OLD_NAMES = {
    integer: 'int, q int, add integer prompt',
    decimal: 'q decimal, add decimal prompt',
    text: 'string, q string, add text prompt',
    date: 'q date, add date prompt',
    dateTime: 'datetime, date time, q date time, q dateTime, add date time prompt, add dateTime prompt',
    note: 'q note, add note prompt',
    acknowledge: 'trigger, q acknowledge, add acknowledge prompt',
    image: 'photo, q picture, q image, add image prompt, add photo prompt',
    audio: 'q audio, add audio prompt',
    video: 'q video, add video prompt',
    file: 'add file prompt',
    barcode: 'q barcode, add barcode prompt',
    geopoint: 'location, gps, q geopoint, q location, add location prompt',
    geotrace: 'q geotrace',
    geoshape: 'q geoshape',
    calculate: 'q calculate, add calculate prompt',
    start: 'start time, get start time',
    end: 'end time, get end time',
    today: 'get today',
    deviceid: 'device id, get device id, imei',
    phonenumber: 'get phone number',
    subscriberid: 'subscriber id, get subscriber id',
    simserial: 'sim id, get sim id',
};
const TYPES = new Map(
    Object.entries(OLD_NAMES).flatMap(([type, old]) => old.split(', ').map((name) => [name, type] as const)),
);
const YES = new Set(['yes', 'true', 'true()']);
export const isYes = (text: string): boolean => YES.has(text.toLowerCase());

/** What the cell "type" says. */
export function readType(
    text: string,
): Pick<Item, 'type' | 'list' | 'other'> & { begin?: string; end?: string } {
    const plain = { list: '', other: false };
    const select = SELECT.exec(text) ?? SPACED.exec(text);
    if (select) return { type: SELECTS[select[1]!]!, list: select[2]!, other: !!select[3] };
    const begin = BEGIN.exec(text) ?? BLOCK.exec(text.replace(/^end/, '-'));
    if (begin) {
        const kind = begin[1] === 'begin' ? begin[2]! : begin[1]!;
        return {
            ...plain,
            type: `begin_${common(kind)}`,
            begin: common(kind),
            list: begin[1] === 'loop' ? (begin[2] ?? '') : '',
        };
    }
    const end = END.exec(text) ?? BLOCK.exec(text.replace(/^begin/, '-'));
    if (end) {
        const kind = common(end[1] === 'end' ? end[2]! : end[1]!);
        return { ...plain, type: `end_${kind}`, end: kind };
    }
    return { ...plain, type: TYPES.get(text) ?? text };
}
const common = (kind: string) => (kind === 'lgroup' || kind === 'looped group' ? 'repeat' : kind);

const outlines = newest(read);
const NONE: Outline = { items: [], all: [], byId: new Map(), byName: new Map() };

export function outlineOf(book: Workbook): Outline {
    const sheet = sheetOf(book, 'survey');
    return sheet ? outlines(sheet) : NONE;
}

function read(sheet: Sheet): Outline {
    const items: Item[] = [];
    const all: Item[] = [];
    const open: { item: Item; kind: string }[] = [];
    const end = (item: Item, row: number, closed: boolean) => {
        item.last = row;
        item.closed = closed;
    };
    sheet.rows.forEach((row, at) => {
        const text = valueOf(sheet, row, 'type');
        const name = valueOf(sheet, row, 'name');
        // A row without a type is a gap or a remark, unless somebody has forgotten the type.
        if (!text && !name && !valueOf(sheet, row, 'label')) return;
        const { begin, end: ends, ...type } = readType(text);
        const inside = open.at(-1);
        // What another program has put between the two rows of its block is part of it.
        if (inside?.item.kind === 'block' && at < inside.item.last) return;
        const disabled = isYes(valueOf(sheet, row, 'disabled'));
        if (ends && inside && !disabled) {
            // Like the converter, go on as if the right word had been written.
            end(inside.item, at, inside.kind === ends);
            open.pop();
            return;
        }
        const parent = inside?.item ?? null;
        const item: Item = {
            id: idOf(row),
            kind: ends
                ? 'stray'
                : !begin || disabled
                  ? 'question'
                  : begin === 'group' || begin === 'loop'
                    ? 'group'
                    : begin === 'repeat'
                      ? 'repeat'
                      : 'block',
            row: at,
            last: at,
            closed: true,
            ...type,
            name,
            disabled,
            parent,
            depth: parent ? parent.depth + 1 : 0,
            children: [],
        };
        (parent?.children ?? items).push(item);
        all.push(item);
        if (item.kind === 'block') {
            // Without its end it is one row, as for the converter.
            const last = endOfBlock(sheet, at, begin!);
            item.closed = last !== undefined;
            if (last !== undefined) {
                item.last = last;
                open.push({ item, kind: begin! });
            }
        } else if (begin && !disabled) {
            item.closed = false;
            open.push({ item, kind: begin });
        }
    });
    for (const { item } of open) end(item, Math.max(item.row, sheet.rows.length - 1), false);
    const byName = new Map<string, Item[]>();
    for (const item of all) if (item.name) byName.set(item.name, [...(byName.get(item.name) ?? []), item]);
    return { items, all, byId: new Map(all.map((item) => [item.id, item])), byName };
}

function endOfBlock(sheet: Sheet, begin: number, kind: string): number | undefined {
    for (let at = begin + 1; at < sheet.rows.length; at++) {
        const edge = BLOCK.exec(valueOf(sheet, sheet.rows[at], 'type'));
        if (edge) return edge[1] === 'end' && edge[2] === kind ? at : undefined;
    }
    return undefined;
}

export const isInside = (item: Item, group: Item): boolean => {
    for (let up = item.parent; up; up = up.parent) if (up === group) return true;
    return false;
};

/** Whether an answer of this one can be named in a rule: it has a name, and is no group. */
export const hasAnswer = (item: Item): boolean =>
    item.kind === 'question' && !!item.name && item.type !== 'note';

/** Types that people never answer. The form fills them in wherever they stand. */
export const FILLED_IN_BY_THE_FORM = new Set(
    (
        'calculate hidden start end today deviceid username phonenumber email subscriberid simserial imei audit ' +
        'start-geopoint background-audio background-geopoint csv-external xml-external calculate_here ' +
        'caseid'
    ).split(' '),
);
