// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import {
    iconAttachFile,
    iconBarcodeScanner,
    iconCalculate,
    iconCalendarToday,
    iconCheckBox,
    iconCheckCircle,
    iconChecklist,
    iconDialpad,
    iconEvent,
    iconFlag,
    iconFolder,
    iconHelp,
    iconHistory,
    iconInfo,
    iconListAlt,
    iconLocationOn,
    iconLooksOne,
    iconMail,
    iconMic,
    iconMyLocation,
    iconNumbers,
    iconPentagon,
    iconPerson,
    iconPhotoCamera,
    iconPin,
    iconPinDrop,
    iconPlayCircle,
    iconPolyline,
    iconRadioButtonChecked,
    iconReplay,
    iconSchedule,
    iconShortText,
    iconSmartphone,
    iconStraighten,
    iconTable,
    iconTableRows,
    iconVideocam,
    iconVisibilityOff,
} from '@/ui/icons/icons';
import type { IconShape } from '@/ui/icons/shape';
import type { Item } from './outline';

// What the builder knows about each type of question. The names that people read are in ../typeWords.ts.

export type Family =
    'text' | 'number' | 'choice' | 'date' | 'place' | 'media' | 'scan' | 'other' | 'structure' | 'hidden';

/** One way in which a question can look, as a word of the column "appearance". */
export interface Look {
    value: string;
    /** The looks it goes together with; any other one is in its place. */
    also?: readonly string[];
}

/** One setting of a type, as in the column "parameters": max-pixels=1024. */
export interface Parameter {
    name: string;
    kind: 'number' | 'yes_no' | 'choice' | 'text';
    values?: readonly string[];
}

export interface TypeInfo {
    type: string;
    family: Family;
    icon: IconShape;
    looks: readonly Look[];
    parameters: readonly Parameter[];
    /** Whether people see it when they fill in the form. */
    asks: boolean;
    /** Whether there is an answer, which rules and the data can name. */
    answers: boolean;
}

/** Looks of which one, and with it any of `with`, can be chosen. */
const looks = (one: readonly string[], together: readonly string[] = []): Look[] => [
    ...one.map((value) => (together.length ? { value, also: together } : { value })),
    ...together.map((value) => ({
        value,
        also: [...one, ...together.filter((other) => other !== value)],
    })),
];

const number = (...names: string[]): Parameter[] => names.map((name) => ({ name, kind: 'number' }));
const text = (...names: string[]): Parameter[] => names.map((name) => ({ name, kind: 'text' }));
const yesNo = (...names: string[]): Parameter[] => names.map((name) => ({ name, kind: 'yes_no' }));
const oneOf = (name: string, ...values: string[]): Parameter => ({ name, kind: 'choice', values });

const COLUMNS = ['columns', 'columns-pack', 'columns-2', 'columns-3', 'columns-4', 'columns-5'];
const LISTED: Look[] = [
    { value: 'minimal', also: ['autocomplete'] },
    { value: 'autocomplete', also: ['minimal'] },
];
/** Rows of a table: the first shows only the wording of the choices, the others only the buttons. */
const IN_TABLE = looks(['label', 'list-nolabel']);
const ONE: readonly Look[] = [
    ...LISTED,
    ...COLUMNS.map((value) => ({ value, also: ['no-buttons', 'quick'] })),
    { value: 'no-buttons', also: [...COLUMNS, 'quick'] },
    { value: 'quick', also: [...COLUMNS, 'no-buttons', 'image-map', 'map'] },
    { value: 'likert' },
    { value: 'image-map', also: ['quick'] },
    { value: 'map', also: ['quick'] },
    ...IN_TABLE,
];
const SEVERAL: readonly Look[] = [
    ...LISTED,
    ...looks(COLUMNS, ['no-buttons']),
    { value: 'image-map' },
    ...IN_TABLE,
];
const CALENDARS = [
    'bangla',
    'islamic',
    'bikram-sambat',
    'buddhist',
    'coptic',
    'ethiopian',
    'myanmar',
    'persian',
];
const ORDER = [...yesNo('randomize'), ...text('seed')];
const FROM_FILE = [...text('value', 'label'), ...ORDER];
const GEO = [...yesNo('allow-mock-accuracy'), ...text('reference-geometry')];

const make = (
    type: string,
    family: Family,
    icon: IconShape,
    more: Partial<TypeInfo> = {},
): [string, TypeInfo] => [
    type,
    { type, family, icon, looks: [], parameters: [], asks: true, answers: true, ...more },
];
const silent = (type: string, icon: IconShape, parameters: Parameter[] = [], answers = true) =>
    make(type, 'hidden', icon, { parameters, answers, asks: false });
const holds = (type: string, icon: IconShape, all: Look[] = []) =>
    make(type, 'structure', icon, { looks: all, answers: false });

/** All types that can be made here, by family, and the blocks that KoboToolbox writes. */
export const TYPES: ReadonlyMap<string, TypeInfo> = new Map([
    make('text', 'text', iconShortText, {
        looks: looks(['multiline', 'numbers', 'url', 'masked']),
        parameters: number('rows'),
    }),
    make('note', 'text', iconInfo, { answers: false }),
    make('integer', 'number', iconPin, { looks: looks(['thousands-sep', 'counter']) }),
    make('decimal', 'number', iconNumbers, { looks: looks(['thousands-sep', 'bearing']) }),
    make('range', 'number', iconStraighten, {
        looks: [...looks(['vertical'], ['no-ticks']), ...looks(['picker', 'rating'])],
        parameters: [
            ...number('start', 'end', 'step', 'tick_interval', 'placeholder'),
            ...text('tick_labelset'),
        ],
    }),
    make('select_one', 'choice', iconRadioButtonChecked, { looks: ONE, parameters: ORDER }),
    make('select_multiple', 'choice', iconCheckBox, { looks: SEVERAL, parameters: ORDER }),
    make('rank', 'choice', iconLooksOne, { parameters: ORDER }),
    make('select_one_from_file', 'choice', iconListAlt, { looks: ONE, parameters: FROM_FILE }),
    make('select_multiple_from_file', 'choice', iconChecklist, { looks: SEVERAL, parameters: FROM_FILE }),
    make('select_one_external', 'choice', iconListAlt, { looks: LISTED }),
    make('acknowledge', 'choice', iconCheckCircle),
    make('date', 'date', iconCalendarToday, {
        looks: looks(['no-calendar', 'month-year', 'year', ...CALENDARS]),
    }),
    make('time', 'date', iconSchedule),
    make('dateTime', 'date', iconEvent, { looks: looks(['no-calendar', ...CALENDARS]) }),
    make('geopoint', 'place', iconLocationOn, {
        looks: looks(['maps', 'placement-map']),
        parameters: [...number('capture-accuracy', 'warning-accuracy'), ...GEO],
    }),
    make('geotrace', 'place', iconPolyline, { parameters: [...yesNo('incremental'), ...GEO] }),
    make('geoshape', 'place', iconPentagon, { parameters: [...yesNo('incremental'), ...GEO] }),
    make('image', 'media', iconPhotoCamera, {
        looks: [
            ...looks(['new', 'new-front', 'annotate'], ['keep-location']),
            ...looks(['draw', 'signature']),
        ],
        parameters: [...number('max-pixels'), ...text('app')],
    }),
    make('audio', 'media', iconMic, {
        looks: looks(['new']),
        parameters: [oneOf('quality', 'normal', 'low', 'voice-only', 'external')],
    }),
    make('video', 'media', iconVideocam, { looks: looks(['new', 'new-front']) }),
    make('file', 'media', iconAttachFile),
    make('barcode', 'scan', iconBarcodeScanner, { looks: looks(['front'], ['hidden-answer']) }),
    holds('begin_group', iconFolder, looks(['field-list', 'table-list'])),
    holds('begin_repeat', iconReplay, looks(['field-list'])),
    holds('begin_loop', iconReplay),
    holds('begin_score', iconTableRows),
    holds('begin_rank', iconLooksOne),
    holds('begin_kobomatrix', iconTable),
    silent('calculate', iconCalculate),
    silent('hidden', iconVisibilityOff),
    silent('start', iconPlayCircle),
    silent('end', iconFlag),
    silent('today', iconCalendarToday),
    silent('username', iconPerson),
    silent('email', iconMail),
    silent('phonenumber', iconDialpad),
    silent('deviceid', iconSmartphone),
    silent('start-geopoint', iconMyLocation),
    silent('background-geopoint', iconPinDrop),
    silent('background-audio', iconMic, [oneOf('quality', 'normal', 'low', 'voice-only')]),
    silent(
        'audit',
        iconHistory,
        [
            oneOf('location-priority', 'no-power', 'low-power', 'balanced', 'high-accuracy'),
            ...number('location-min-interval', 'location-max-age'),
            ...yesNo('track-changes', 'identify-user'),
            oneOf('track-changes-reasons', 'on-form-edit'),
        ],
        false,
    ),
    silent('csv-external', iconTable, [], false),
    silent('xml-external', iconTable, [], false),
]);

const others = new Map<string, TypeInfo>();

/** What is known about the type of an item. A type that nobody knows has its own name and the family "other". */
export function infoOf(item: Pick<Item, 'type' | 'kind'>): TypeInfo {
    const known = TYPES.get(item.type);
    if (known) return known;
    const key = `${item.kind} ${item.type}`;
    let info = others.get(key);
    if (!info) {
        [, info] = make(item.type, 'other', iconHelp, { answers: item.kind === 'question' });
        others.set(key, info);
    }
    return info;
}

/** The words of the column "appearance". One with brackets, such as search('a', 'b'), is one word. */
export const looksIn = (appearance: string): string[] =>
    appearance.match(/(?:\((?:'[^']*'|"[^"]*"|[^)'"])*\)|\S)+/g) ?? [];

/** What the column "parameters" says, by name: "max-pixels=1024 app=x" as the converter reads it. */
export const parametersIn = (parameters: string): Map<string, string> =>
    new Map(
        parameters
            .split(/[\s,;]+/)
            .filter((pair) => pair.includes('='))
            .map((pair) => [
                pair.slice(0, pair.indexOf('=')).toLowerCase(),
                pair.slice(pair.indexOf('=') + 1),
            ]),
    );

/** Looks of old forms that say the same as one in the list, or that have a number behind them. */
const sameLook = (look: string): string =>
    look
        .toLowerCase()
        .replace(/-\d+$/, '')
        .replace(/^(quickcompact|compact|horizontal|horizontal-compact|columns-pack)$/, 'columns')
        .replace(/^search(\(.*)?$/s, 'autocomplete')
        .replace(/^(front|new-front|selfie)$/, 'new-front')
        .replace(/^thousand-sep$/, 'thousands-sep');
const knowsLook = (info: TypeInfo, look: string) =>
    info.looks.some(({ value }) => sameLook(value) === sameLook(look));

const all = [...TYPES.values()];

/** The looks that still make sense for another type. What no type knows stays. */
export function looksFor(appearance: string, type: string): string {
    const now = looksIn(appearance);
    const to = TYPES.get(type);
    const kept = now.filter(
        (look) => (to && knowsLook(to, look)) || !all.some((info) => knowsLook(info, look)),
    );
    return kept.length === now.length ? appearance : kept.join(' ');
}

/** The parameters that still make sense for another type. What no type knows stays. */
export function parametersFor(parameters: string, type: string): string {
    const now = [...parametersIn(parameters)];
    const knows = (info: TypeInfo | undefined, name: string) =>
        !!info?.parameters.some((parameter) => parameter.name === name);
    const kept = now.filter(
        ([name]) => knows(TYPES.get(type), name) || !all.some((info) => knows(info, name)),
    );
    return kept.length === now.length ? parameters : kept.map((pair) => pair.join('=')).join(' ');
}
