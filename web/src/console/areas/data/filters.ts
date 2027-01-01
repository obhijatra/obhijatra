// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, watch } from 'vue';
import { type LocationQuery, useRoute, useRouter } from 'vue-router';
import type { RecordFilter, RecordSelection } from '@/lib/api/types.gen';
import { formatDate, formatList, formatNumber, toLatinDigits, toLocalDigits } from '@/lib/i18n';
import { addDays, fromIso, toDate, toIso } from '@/ui/use/dates';
import { useForm } from './form';
import { isNumber } from './numeral';
import { keepQuest, questOf } from './opened';
import { type Shape, type Sort, sortOf } from './shape';
import { topic } from './titles';
import { d, type DataKey } from './words';

// Which records a page is about. All of it is in the address, so that a list can be sent to
// somebody, kept as a bookmark, and taken along from the table to the charts, the map and the export.
// The exception is what is asked about the answers of an opened encrypted form: see opened.ts.

export type Op = 'in' | 'eq' | 'gte' | 'lte' | 'contains' | 'filled' | 'empty';

/** One condition: a question, or something about the record itself such as @received. */
export interface Part {
    field: string;
    op: Op;
    /** For "in" the names of the choices with a space between them, which no name can hold. */
    value: string;
}

export const STATES = ['received', 'has_issues', 'approved', 'rejected'] as const;
export type State = (typeof STATES)[number];

const OPS: readonly Op[] = ['in', 'eq', 'gte', 'lte', 'contains', 'filled', 'empty'];

/** What a condition can say about each sort of answer. */
export function opsFor(sort: Sort): readonly Op[] {
    switch (sort) {
        case 'choice':
        case 'choices':
            return ['in', 'filled', 'empty'];
        case 'number':
            return ['gte', 'lte', 'eq', 'filled', 'empty'];
        case 'date':
        case 'moment':
            return ['gte', 'lte', 'filled', 'empty'];
        case 'text':
        case 'time':
            return ['contains', 'eq', 'filled', 'empty'];
    }
    return ['filled', 'empty'];
}

const SOURCES = ['device', 'web', 'public', 'openrosa', 'import'] as const;

/** What the answer to a question, or a property such as @account, is chosen from. Each is there once. */
export function choicesOf(shape: Shape, field: string, people: readonly { id: string }[]): string[] {
    if (field === '@account') return people.map((p) => p.id);
    if (field === '@version') return shape.allVersions.map((v) => v.id);
    if (field === '@source') return [...SOURCES];
    return shape.codes(field);
}

/** What can be asked about a record itself. */
export const PROPERTIES: Record<string, { label: DataKey; sort: Sort }> = {
    '@account': { label: 'collected_by', sort: 'choice' },
    '@received': { label: 'received', sort: 'moment' },
    '@completed': { label: 'finished', sort: 'moment' },
    '@version': { label: 'version', sort: 'choice' },
    '@source': { label: 'source', sort: 'choice' },
    // Chosen on the page of a link, not in the list of questions: that one does not know the links.
    '@link': { label: 'link', sort: 'choice' },
    '@conflict': { label: 'conflict', sort: 'file' },
    '@files_missing': { label: 'files_missing', sort: 'file' },
    '@flags': { label: 'flags', sort: 'file' },
};

export const fieldSort = (shape: Shape, field: string): Sort => {
    const found = shape.field(field);
    return PROPERTIES[field]?.sort ?? (found ? sortOf(found) : 'text');
};

export const fieldLabel = (shape: Shape, field: string): string => {
    const property = PROPERTIES[field];
    return property ? d(property.label) : shape.label(field);
};

const write = ({ field, op, value }: Part) => [field, op, ...(value ? [value] : [])].join('~');

function read(text: string): Part | null {
    const [field = '', op = '', ...value] = text.split('~');
    if (!field || !OPS.includes(op as Op)) return null;
    return { field, op: op as Op, value: value.join('~') };
}

const one = (query: LocationQuery, name: string) => {
    const v = query[name];
    return (Array.isArray(v) ? v[0] : v) ?? '';
};
const all = (query: LocationQuery, name: string) =>
    [query[name] ?? []].flat().filter((v): v is string => !!v);

export interface Asked {
    search: string;
    state: State | null;
    parts: Part[];
}

export function readAsked(query: LocationQuery): Asked {
    const state = one(query, 'state') as State;
    return {
        search: one(query, 'q'),
        state: STATES.includes(state) ? state : null,
        parts: all(query, 'where')
            .map(read)
            .filter((p) => p !== null),
    };
}

/** The parts of the address that say which records are meant; the others belong to one page. */
export function carried(query: LocationQuery): LocationQuery {
    const names = ['q', 'state', 'where', 'quest'];
    return Object.fromEntries(names.filter((k) => query[k]).map((k) => [k, query[k]!]));
}

/** An address with one condition more. */
export const withPart = (query: LocationQuery, part: Part): LocationQuery => ({
    ...query,
    where: [...all(query, 'where'), write(part)],
});

/** The first moment of a day, where the person is. */
const startOf = (iso: string) => toDate(fromIso(iso)!).setHours(0, 0, 0, 0);
const dayAfter = (iso: string) => toIso(addDays(fromIso(iso)!, 1));

/** One condition as the server takes it, or null when it makes no sense for this form. */
export function toFilter(shape: Shape, { field, op, value }: Part): RecordFilter | null {
    const own = field in PROPERTIES;
    if (!own && !shape.field(field)) return null;
    const sort = fieldSort(shape, field);
    if (!opsFor(sort).includes(op)) return null;
    if (op === 'filled' || op === 'empty') return { field, op };
    if (!value) return null;
    if (op === 'in') return { field, op, values: value.split(' ').filter(Boolean) };
    if (sort === 'text' && shape.field(field)?.calculated) return ofWorked({ field, op, value });
    if (sort !== 'date' && sort !== 'moment') return { field, op, value };
    if (!fromIso(value)) return null;
    // "Until the 26th" takes in the whole day, also where the time of day is stored with it.
    const upTo = op === 'lte';
    const from = upTo ? dayAfter(value) : value;
    if (own) return { field, op: upTo ? 'lt' : 'gte', value: String(startOf(from)) };
    return { field, op: upTo ? 'lt' : 'gte', value: from };
}

/** A form works out numbers in 0-9, but a page may show them in Bangla digits, and so people type them. */
function ofWorked(filter: RecordFilter & { value: string }): RecordFilter {
    const number = toLatinDigits(filter.value);
    if (number === filter.value || !isNumber(number)) return filter;
    return { any: [filter, { ...filter, value: number }] };
}

export function selectionOf(shape: Shape, { search, state, parts }: Asked): RecordSelection {
    const where = [
        ...(state ? [{ field: '@review', op: 'eq', value: state }] : []),
        ...parts.map((p) => toFilter(shape, p)).filter((f) => f !== null),
    ];
    return { ...(search && { search }), ...(where.length && { where: { all: where } }) };
}

/** The same records, narrowed down by one more condition: for one group of a comparison, say. */
export const andWhere = (selection: RecordSelection, filter: RecordFilter): RecordSelection => ({
    ...selection,
    where: { all: [...(selection.where?.all ?? (selection.where ? [selection.where] : [])), filter] },
});

/** A condition in words: "Union: Raomari or Haldia". `person` gives the names of accounts. */
export function partText(shape: Shape, part: Part, person: (id: string) => string): string {
    const { field, op, value } = part;
    const question = topic(fieldLabel(shape, field));
    if (field === '@link') return d('where_link');
    if (field === '@conflict' || field === '@files_missing' || field === '@flags')
        return d(
            op === 'filled' ? `${field.slice(1) as 'conflict'}_yes` : `${field.slice(1) as 'conflict'}_no`,
        );
    if (op === 'filled') return d('where_filled', { question });
    if (op === 'empty') return d('where_empty', { question });
    const sort = fieldSort(shape, field);
    let answer = value;
    if (op === 'in')
        answer = formatList(
            value.split(' ').map((v) => choiceText(shape, field, v, person)),
            'disjunction',
        );
    else if (sort === 'number') answer = formatNumber(Number(value), { maximumFractionDigits: 15 });
    else if (fromIso(value)) answer = formatDate(toDate(fromIso(value)!), 'short');
    const about = { question, answer };
    if (sort === 'date' || sort === 'moment') return d(op === 'gte' ? 'where_since' : 'where_until', about);
    if (op === 'gte') return d('where_gte', about);
    if (op === 'lte') return d('where_lte', about);
    return d(op === 'contains' ? 'where_contains' : 'where_is', about);
}

export function choiceText(
    shape: Shape,
    field: string,
    value: string,
    person: (id: string) => string,
): string {
    if (field === '@account') return person(value) || d('nobody');
    if (field === '@version') return toLocalDigits(shape.version(value) || value);
    if (field === '@source') return sourceText(value);
    return shape.choice(field, value);
}

export const sourceText = (source: string): string =>
    (SOURCES as readonly string[]).includes(source)
        ? d(`source_${source as (typeof SOURCES)[number]}`)
        : source;

const aboutAnswers = (part: Part): boolean => !part.field.startsWith('@');

/**
 * Which records the page on screen is about, and how to change that. An address can come from
 * somebody who may see more, or from before a question was taken out: conditions about answers that
 * cannot be read here, or that make no sense, are left out.
 */
export function useAsked() {
    const route = useRoute();
    const router = useRouter();
    const form = useForm();
    /** Whether the server must not learn what is asked, because it cannot read the answers either. */
    const secret = computed(() => form.sealed && form.readable);
    const asked = computed((): Asked => {
        const all = readAsked(route.query);
        const quest = secret.value ? questOf(form.form.id, one(route.query, 'quest')) : undefined;
        if (quest) {
            all.search ||= quest.search;
            all.parts.push(...quest.parts);
        }
        all.parts = all.parts.filter((p) => toFilter(form.shape, p));
        if (form.readable) return all;
        return {
            search: form.singly ? all.search : '',
            state: all.state,
            parts: all.parts.filter((p) => !aboutAnswers(p)),
        };
    });

    /** Changes parts of the address; null takes one away. */
    function put(change: Record<string, string | string[] | null>): void {
        const query = { ...route.query };
        for (const [name, value] of Object.entries(change)) {
            if (value === null || value.length === 0) delete query[name];
            else query[name] = value;
        }
        void router.replace({ query });
    }

    function ask(change: Partial<Asked>): void {
        if (!secret.value) {
            const { search, state, parts } = change;
            put({
                ...(search !== undefined && { q: search }),
                ...(state !== undefined && { state }),
                ...(parts && { where: parts.map(write) }),
            });
            return;
        }
        const { search, state, parts } = { ...asked.value, ...change };
        const own = parts.filter(aboutAnswers);
        put({
            q: null,
            state,
            where: parts.filter((p) => !aboutAnswers(p)).map(write),
            quest: search || own.length ? keepQuest(form.form.id, { search, parts: own }) : null,
        });
    }
    // Links from one page to another, and what was asked before the key was opened.
    watch(
        () => secret.value && (!!one(route.query, 'q') || readAsked(route.query).parts.some(aboutAnswers)),
        (written) => written && ask({}),
        { immediate: true },
    );
    return {
        asked,
        narrowed: computed(() => !!asked.value.search || !!asked.value.state || asked.value.parts.length > 0),
        put,
        search: computed({ get: () => asked.value.search, set: (search: string) => ask({ search }) }),
        setState: (state: State | null) => ask({ state }),
        setParts: (parts: Part[]) => ask({ parts }),
        clear: () => ask({ search: '', state: null, parts: [] }),
    };
}
export type AskedAddress = ReturnType<typeof useAsked>;
