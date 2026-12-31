// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';
import type { Problem, SheetRole, Workbook } from '@/converter/types';
import type { FormOut, ListName } from '@/lib/api/types.gen';
import type { Attached } from '../forms/save';
import type { KnownCodes } from './model/choices';
import type { Differences } from './model/differences';

// What is around the form on screen: its files, what is wrong with it, and whether the server has it.

/**
 * saved: the server has what is on screen. waiting: a change will be saved in a moment. saving: it is on its way.
 * offline: there is no connection; it goes on by itself later. refused: the server does not take it; `refusal` says
 * why. conflict: somebody else has saved the form since.
 */
export type Saving = 'saved' | 'waiting' | 'saving' | 'offline' | 'refused' | 'conflict';

/** Where in the form a problem belongs. */
export interface Spot {
    /** The sheet. "settings" has no more than a key. */
    role?: SheetRole;
    /** The question or group: its number, see idOf(). */
    id?: number;
    /** The number of a row of the sheet "survey" that is no question, see idOf(). */
    row?: number;
    /** The list of choices, and the number of the choice's row, see idOf(). */
    list?: string;
    choice?: number;
    /** What the cell is for, as in model/sheets.ts: "label", "relevant". */
    key?: string;
    language?: string | null;
}

export interface Found {
    problem: Problem;
    spot: Spot;
}

/** What somebody else has saved in the meantime. */
export interface Theirs {
    /** Who, and when in ms. The name is empty when the server does not know. */
    person: { id: string; name: string };
    at: number;
    /** They saved a draft, published it, or threw it away. */
    what: 'saved' | 'published' | 'discarded';
    /**
     * What they changed since the state from which both began, and what is changed on this page. Null when they put
     * a finished XForm in its place, which cannot be shown here.
     */
    readonly changed: Differences | null;
    readonly mine: Differences;
}

export interface Session {
    readonly saving: Saving;
    /** When the server last took it, in ms. 0 when it has no draft yet. */
    readonly savedAt: number;
    /** Why the server does not take the form, or cannot be reached. */
    readonly refusal: string;
    /** Set while `saving` is "conflict". Nothing is saved until the person has chosen one of the two ways. */
    readonly theirs: Theirs | null;
    /** Whether the page asks for that choice now. People may close it to look at their work first. */
    deciding: boolean;
    /** Shows what the other person has saved, and drops what was changed here. False when it cannot be shown here. */
    takeTheirs(): Promise<boolean>;
    /** Makes a new form of what is on screen. The other person's draft stays as it is. */
    keepAsCopy(): Promise<FormOut>;
    /** What the converter found in the newest state it has seen: mistakes first, then warnings and hints. */
    readonly problems: readonly Found[];
    /** Whether the converter has not seen the newest state yet. */
    readonly checking: boolean;
    /** Why the converter could not look at it, in words; empty when it could. `check()` tries once more. */
    readonly unchecked: string;
    check(): void;
    /** The form for devices, made of the newest state without mistakes. */
    readonly xform: string | null;
    /** Pictures, sounds, films and lists that go with the form. */
    readonly files: readonly Attached[];
    addFiles(files: readonly File[]): void;
    removeFile(name: string): void;
    /**
     * Files that were chosen here and cannot be saved, and why, in words, as long as the form asks for them. Everything
     * else is saved without them. `stays` means that the form keeps the file of this name that it had before.
     */
    readonly lost: readonly { name: string; why: string; stays?: boolean }[];
    /** The person knows of the files in whose place the one before stays. */
    heard(): void;
    /** All files that the form has had since the page was opened: by the name, the ID of its shared list or "". */
    readonly had: ReadonlyMap<string, string>;
    /** The shared lists of the project. */
    readonly lists: readonly ListName[];
    /** Takes the rows of a shared list, by its ID, in place of the file `name`, such as "villages.csv". */
    useList(name: string, list: string): void;
    /** One of the files, also a list that the converter makes itself; null when there is none of this name. */
    contentOf(name: string): Promise<Blob | null>;
    /** An address at which the page can show one of the files; null when there is none of this name. */
    addressOf(name: string): Promise<string | null>;
    /**
     * What was published already and stands in records: the names of the questions, and the codes of the choices of
     * each by its name, also of one without choices. And its versions, newest first.
     */
    readonly published: {
        names: ReadonlySet<string>;
        codes: KnownCodes;
        versions: readonly string[];
        formId: string;
    };
    /** Saves now instead of in a moment. Resolves to whether the server has it. */
    save(): Promise<boolean>;
    /** The form as a spreadsheet. */
    spreadsheet(): Promise<Blob>;
    /** The workbook before anybody has changed it, as the server gave it. */
    readonly start: Workbook;
}

export const sessionKey: InjectionKey<Session> = Symbol('session');

export function useSession(): Session {
    const session = inject(sessionKey);
    if (!session) throw new Error('No form is open');
    return session;
}
