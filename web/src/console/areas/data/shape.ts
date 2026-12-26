// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Field, RecordForm } from '@/lib/api/types.gen';
import { locale, toLocalDigits } from '@/lib/i18n';
import { d, type DataKey } from './words';

// The questions of a form over all its versions: which there are, where they stand, and what they
// and their choices are called.

/** What an answer is, for showing it, narrowing a list by it and summing it up. */
export type Sort =
    | 'choice'
    | 'choices'
    | 'number'
    | 'date'
    | 'moment'
    | 'time'
    | 'place'
    | 'line'
    | 'file'
    | 'text'
    | 'entries'
    | 'group';

const SORTS: Record<string, Sort> = {
    select1: 'choice',
    select: 'choices',
    rank: 'choices',
    int: 'number',
    decimal: 'number',
    date: 'date',
    dateTime: 'moment',
    time: 'time',
    geopoint: 'place',
    geotrace: 'line',
    geoshape: 'line',
    binary: 'file',
};

export function sortOf(field: Field): Sort {
    if (field.kind === 'group') return 'group';
    if (field.kind === 'repeat') return 'entries';
    return SORTS[field.type ?? ''] ?? 'text';
}

/** What the app notes down by itself has no words in the form, and most forms use these names. */
const NOTED: Record<string, DataKey> = {
    start: 'noted_start',
    end: 'noted_end',
    today: 'noted_today',
    deviceid: 'noted_deviceid',
    username: 'noted_username',
    phonenumber: 'noted_phonenumber',
    instanceName: 'noted_instance_name',
    instanceID: 'record_id',
};

type Words = Record<string, string> | undefined;

/** The tag of a form's language: `bn` of `বাংলা (bn)`, or by its name where it gives none. */
function tagOf(language: string): string {
    const tag = /\(([\w-]+)\)\s*$/.exec(language)?.[1] ?? language;
    if (/^(bangla|bengali|বাংলা)$/i.test(tag)) return 'bn';
    return /^english$/i.test(tag) ? 'en' : tag.toLowerCase();
}

/** Ends the path of a question that is a group or a repeat in other versions of the form: who# beside who. */
const PLAIN = '#';

/** What a question or a group is called in the form itself. */
export const nameOf = (path: string): string => path.slice(path.lastIndexOf('/') + 1).replace(PLAIN, '');

/** The most things that are named for one code. */
const MEANINGS = 5;

export class Shape {
    readonly fields: readonly Field[];
    readonly languages: readonly string[];
    private readonly byPath: ReadonlyMap<string, Field>;
    private readonly below = new Map<string, Field[]>();
    private readonly choices = new Map<string, ReadonlyMap<string, Words[]>>();
    private readonly versions: ReadonlyMap<string, string>;

    constructor(private readonly of: RecordForm) {
        this.fields = of.fields;
        this.languages = of.languages;
        this.byPath = new Map(of.fields.map((f) => [f.path, f]));
        this.versions = new Map(of.versions.map((v) => [v.id, v.name]));
        for (const f of of.fields) {
            const above = f.path.split('/').slice(0, -1).join('/');
            this.below.set(above, [...(this.below.get(above) ?? []), f]);
        }
    }

    field(path: string): Field | undefined {
        return this.byPath.get(path);
    }

    /** The field that a path stands for in the answers of one version. */
    fieldIn(version: string, path: string): Field | undefined {
        const plain = path + PLAIN;
        return this.byPath.get(this.of.plain[plain]?.includes(version) ? plain : path);
    }

    /** What stands directly in a group or a repeat; '' for the form itself. */
    inside(path: string): readonly Field[] {
        return this.below.get(path) ?? [];
    }

    /** What people call the version, such as 2026122601. */
    version(id: string): string {
        return this.versions.get(id) ?? '';
    }

    get allVersions() {
        return this.of.versions;
    }

    /** The language of the form that goes with the language of the page. */
    get language(): string {
        return (
            this.of.languages.find((l) => tagOf(l).split('-')[0] === locale.value) ?? this.of.default_language
        );
    }

    /** Words of the form in a language, else in the one the form begins with, else in any. */
    words(of: Words, language = this.language): string {
        if (!of) return '';
        return (of[language] || of[this.of.default_language] || Object.values(of).find(Boolean) || '').trim();
    }

    /** What a question or a group is called; its name in the form when nobody gave it words. */
    label(path: string, language?: string): string {
        const field = this.byPath.get(path);
        const name = nameOf(path);
        const label =
            this.words(field?.label, language) || (field?.meta && NOTED[name] ? d(NOTED[name]) : name);
        return path.endsWith(PLAIN) ? d('as_question', { name: label }) : label;
    }

    /** What each code of a question's list stands for. */
    private meanings(path: string): ReadonlyMap<string, Words[]> {
        const known = this.choices.get(path);
        if (known) return known;
        const all = new Map<string, Words[]>();
        for (const { value, label } of this.byPath.get(path)?.choices ?? []) {
            const have = all.get(value);
            if (have) have.push(label);
            else all.set(value, [label]);
        }
        this.choices.set(path, all);
        return all;
    }

    /** The codes of a question's list, each once. */
    codes(path: string): string[] {
        return [...this.meanings(path).keys()];
    }

    /**
     * What a choice is called. A choice that the form does not have (any more) is its own name. A code
     * can stand for several things, as area codes do that begin anew in every district; another answer
     * decides which, so it is shown with all of them, as in the server's exports.
     */
    choice(path: string, value: string, language?: string): string {
        const labels = this.meanings(path).get(value) ?? [];
        const all = [...new Set(labels.map((l) => this.words(l, language) || value))];
        if (all.length < 2) return all[0] ?? value;
        return `${value} (${[...all.slice(0, MEANINGS), ...(all.length > MEANINGS ? ['…'] : [])].join(' / ')})`;
    }

    /** The groups and repeats around a field, outermost first. */
    around(path: string): Field[] {
        const parts = path.split('/').slice(0, -1);
        return parts
            .map((_, i) => this.byPath.get(parts.slice(0, i + 1).join('/')))
            .filter((f) => f !== undefined);
    }

    /** Whether the field can have several answers in one record because it is inside a repeat. */
    inRepeat(path: string): boolean {
        return this.around(path).some((f) => f.kind === 'repeat');
    }

    /** "Household member › Age": enough to tell apart two questions with the same words. */
    fullLabel(path: string, language?: string): string {
        const above = this.around(path).filter((f) => this.words(f.label, language));
        return [...above.map((f) => f.path), path].map((p) => this.label(p, language)).join(' › ');
    }

    /** "Household member 2 › Age": the same for one answer, `member[2]/age`, with the entries it is in. */
    labelAt(path: string, at: string): string {
        const names: string[] = [];
        let above = '';
        for (const part of at.split('/')) {
            const [name = '', number] = part.split(/[[\]]/);
            above = above ? `${above}/${name}` : name;
            if (number || above === path)
                names.push(this.label(above) + (number ? ` ${toLocalDigits(number)}` : ''));
        }
        return names.join(' › ');
    }

    /** The name of the group around a field, for lists of questions. */
    groupLabel(path: string): string {
        return this.around(path)
            .filter((f) => this.words(f.label))
            .map((f) => this.label(f.path))
            .join(' › ');
    }

    /** Questions with one answer in each record, and how many entries a repeat has. */
    get columns(): Field[] {
        return this.fields.filter(
            (f) => f.kind !== 'group' && !this.inRepeat(f.path) && !(f.read_only && !f.calculated && !f.meta),
        );
    }

    /** The first columns of a table nobody has arranged yet. */
    get firstColumns(): string[] {
        const plain = this.columns.filter(
            (f) => !f.meta && f.kind === 'value' && !['file', 'line', 'place'].includes(sortOf(f)),
        );
        return plain.slice(0, 4).map((f) => f.path);
    }

    ofSort(...sorts: Sort[]): Field[] {
        return this.fields.filter((f) => sorts.includes(sortOf(f)));
    }
}
