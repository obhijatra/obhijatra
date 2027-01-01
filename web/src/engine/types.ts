// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// ---- Text ----

export interface TextStyle {
    readonly color?: string;
    readonly fontFamily?: string;
    readonly fontSize?: string;
    readonly align?: 'left' | 'center' | 'right';
}

/** A piece of formatted text. There is no raw HTML in it: tags the form language does not know are left out. */
export type TextNode =
    | { readonly kind: 'text'; readonly text: string }
    | { readonly kind: 'break' }
    | { readonly kind: 'link'; readonly href: string; readonly children: readonly TextNode[] }
    | {
          readonly kind: 'heading';
          readonly level: 1 | 2 | 3 | 4 | 5 | 6;
          readonly children: readonly TextNode[];
      }
    | {
          readonly kind: 'strong' | 'emphasis' | 'underline' | 'bullets' | 'numbers' | 'item';
          readonly children: readonly TextNode[];
      }
    | {
          readonly kind: 'paragraph' | 'block' | 'span';
          readonly style: TextStyle | null;
          readonly children: readonly TextNode[];
      };

export interface Text {
    /** Without formatting: for search, screen readers and titles. */
    readonly plain: string;
    readonly nodes: readonly TextNode[];
}

/** Names of files that came with the form, as passed to `attachments`. */
export interface Media {
    readonly image: string | null;
    readonly bigImage: string | null;
    readonly audio: string | null;
    readonly video: string | null;
}

export interface Language {
    /** The name to pass to `setLanguage`; empty when the form has no languages. */
    readonly name: string;
    /** Its language tag (`bn`), when the form gives one: `বাংলা (bn)`. */
    readonly tag: string | null;
    readonly isDefault: boolean;
}

// ---- Appearance ----

export type Calendar =
    'ethiopian' | 'coptic' | 'islamic' | 'bikram-sambat' | 'myanmar' | 'persian' | 'buddhist';

/** The `appearance` words of a question or group, read into what they ask of the screen. */
export interface Appearance {
    readonly text: string;
    /** Share of the row, 1 to 12, on a grid form (`w1` to `w12`). */
    readonly width: number | null;
    /** `columns` and `horizontal` are `auto`; `columns-pack` and `horizontal-compact` are `pack`. */
    readonly columns: number | 'auto' | 'pack' | null;
    readonly calendar: Calendar | null;
    /** Go to the next screen as soon as a choice is made. */
    readonly quick: boolean;
    readonly minimal: boolean;
    readonly autocomplete: boolean;
    readonly noButtons: boolean;
    readonly imageMap: boolean;
    readonly likert: boolean;
    /** Rows of a table of choices: `labels` heads the columns, `buttons` has no labels of its own. */
    readonly list: 'labels' | 'buttons' | null;
    /** `show` lets the person choose on a map, `place` also lets them move the marker. */
    readonly map: 'show' | 'place' | null;
    readonly multiline: boolean;
    readonly numbers: boolean;
    /** Which other keys `numbers` needs: those of a telephone, or a decimal point. */
    readonly keypad: 'phone' | 'decimal' | null;
    readonly url: boolean;
    readonly thousandsSeparator: boolean;
    readonly masked: boolean;
    readonly hidden: boolean;
    readonly counter: boolean;
    readonly bearing: boolean;
    readonly date: 'spinner' | 'month-year' | 'year' | null;
    readonly range: 'vertical' | 'picker' | 'rating' | null;
    readonly noTicks: boolean;
    readonly capture: 'new' | 'front' | 'annotate' | 'draw' | 'signature' | null;
    readonly fieldList: boolean;
    readonly tableList: boolean;
    /** Another Android app that answers the question (`ex:…`). A browser cannot open it. */
    readonly external: string | null;
    readonly printer: string | null;
    /** The `search(…)` words as written; the choices have already been taken from the file. */
    readonly search: string | null;
    /** Words that are not known here, kept for the screen to use or ignore. */
    readonly others: readonly string[];
}

// ---- Answers ----

export interface GeoPoint {
    readonly lat: number;
    readonly lon: number;
    readonly alt: number | null;
    /** In metres. */
    readonly acc: number | null;
}

/** A photo, recording or other file that answers a question. The bytes are fetched only when asked for. */
export interface SessionFile {
    readonly name: string;
    readonly type: string;
    readonly size: number;
    blob(): Promise<Blob>;
}

/** Type of question and what its answer is. An answer that is not there is null, or an empty list. */
export interface Answers {
    text: string | null;
    barcode: string | null;
    integer: number | null;
    decimal: number | null;
    range: number | null;
    /** `2026-12-26` */
    date: string | null;
    /** `14:05:00` */
    time: string | null;
    /** `2026-12-26T14:05:00+06:00` */
    datetime: string | null;
    select_one: string | null;
    select_multiple: readonly string[];
    rank: readonly string[];
    geopoint: GeoPoint | null;
    geotrace: readonly GeoPoint[];
    geoshape: readonly GeoPoint[];
    image: SessionFile | null;
    audio: SessionFile | null;
    video: SessionFile | null;
    file: SessionFile | null;
    acknowledge: boolean;
}
export type QuestionType = keyof Answers;

type FileType = 'image' | 'audio' | 'video' | 'file';
/** What `setValue` takes: the answer itself, or a file as the browser gives it. */
export type AnswerInput<T extends QuestionType> = T extends FileType ? Blob | null : Answers[T];

/** Settings of single questions (XLSForm `parameters`); null where the form says nothing. */
export interface Settings {
    readonly rows: number | null;
    readonly accuracyThreshold: number | null;
    readonly unacceptableAccuracyThreshold: number | null;
    readonly allowMockAccuracy: boolean;
    readonly maxPixels: number | null;
    /** `voice-only`, `low`, `normal`, `external` for audio. */
    readonly quality: string | null;
    readonly incremental: boolean;
    readonly autoplay: 'audio' | 'video' | null;
    /** Media types for a file input: `image/*`, `application/pdf,.docx`. */
    readonly accept: string | null;
    readonly range: RangeSettings | null;
}

export interface RangeSettings {
    readonly start: number;
    readonly end: number;
    readonly step: number;
    readonly tickInterval: number | null;
    readonly placeholder: number | null;
    readonly ticks: readonly { readonly value: number; readonly label: Text }[];
}

export interface Choice {
    readonly value: string;
    /** The code when the list has no words for it any more. */
    readonly label: Text;
    /** No longer in the list; offered because the record holds it. */
    readonly gone: boolean;
    readonly media: Media;
    /** Other columns of the choice list, such as `geometry`. */
    readonly properties: Readonly<Record<string, string>>;
}

export interface Problem {
    readonly kind: 'required' | 'constraint';
    /** The form's own words; null when it has none and the app must say it. */
    readonly message: Text | null;
}

// ---- The form as it is being filled in. Everything on these is reactive in Vue. ----

interface NodeBase {
    /** Unique within the session; does not change when entries of a repeat are removed. */
    readonly id: string;
    /** As the ODK format writes it, with positions: `/data/hh[2]/name`. */
    readonly path: string;
    /** Without the root and positions, as the server names it: `hh/name`. */
    readonly field: string;
    readonly parent: ParentNode | null;
    readonly label: Text | null;
    readonly appearance: Appearance;
    readonly relevant: boolean;
    /** Relevant, and with something to show. */
    readonly visible: boolean;
}

export interface Group extends NodeBase {
    readonly kind: 'group';
    readonly media: Media;
    readonly children: readonly FormNode[];
}

export interface Repeat extends NodeBase {
    readonly kind: 'repeat';
    readonly media: Media;
    readonly instances: readonly RepeatInstance[];
    /** False when the form fixes the number of entries, and when the record is only being looked at. */
    readonly canChange: boolean;
    /** Entries taken out because the number asked for went down. They return if it goes up again. */
    readonly setAside: number;
    /** Adds an entry after the given one, or at the end. */
    add(after?: RepeatInstance): RepeatInstance;
    /** Takes an entry out. Calling what it returns puts it back with its answers. */
    remove(instance: RepeatInstance): () => RepeatInstance;
}

export interface RepeatInstance extends NodeBase {
    readonly kind: 'instance';
    readonly parent: Repeat;
    /** 1 for the first. */
    readonly position: number;
    readonly children: readonly FormNode[];
}

interface Asked extends NodeBase {
    readonly hint: Text | null;
    readonly guidance: Text | null;
    readonly media: Media;
}

export interface Note extends Asked {
    readonly kind: 'note';
    /** The value of a read-only question, as text. */
    readonly value: string | null;
}

export type QuestionStatus = 'answered' | 'empty' | 'missing' | 'problem';

export interface QuestionOf<T extends QuestionType> extends Asked {
    readonly kind: 'question';
    readonly type: T;
    readonly settings: Settings;
    readonly readonly: boolean;
    readonly required: boolean;
    readonly value: Answers[T];
    readonly answered: boolean;
    /** For `select_one`, `select_multiple` and `rank`; empty for the rest. */
    readonly choices: readonly Choice[];
    /** What is wrong with the answer at this moment, whether or not the person has been told. */
    readonly problem: Problem | null;
    /** What to show: a problem found by Next, by `check` or at the end, until it is put right. */
    readonly error: Problem | null;
    readonly status: QuestionStatus;
    setValue(value: AnswerInput<T>): void;
    clear(): void;
    /** Shows this question's problem, if it has one. For leaving a field on a screen with several. */
    check(): Problem | null;
}

export type Question = { [T in QuestionType]: QuestionOf<T> }[QuestionType];
export type FormNode = Group | Repeat | Question | Note;
export type ParentNode = Group | Repeat | RepeatInstance;
export type AnyFormNode = FormNode | RepeatInstance;

// ---- Screens ----

export interface Page {
    readonly id: string;
    /**
     * `question`: one question or note. `group`: a field list, whose questions stand together; `node` is then a
     * group or an entry of a repeat. `repeat`: the overview of a repeat's entries. `form`: everything at once.
     */
    readonly kind: 'question' | 'group' | 'repeat' | 'form';
    readonly node: AnyFormNode | null;
    /** What the page shows, in order. */
    readonly nodes: readonly AnyFormNode[];
    /** Groups and entries the page is in, outermost first. */
    readonly trail: readonly ParentNode[];
    /** Every question on the page that can be answered now. */
    readonly questions: readonly Question[];
    /** The page's place in form order. It does not change with the answers; null for notes and overviews. */
    readonly number: { readonly section: number | null; readonly question: number | null };
}

export interface FieldProblem {
    readonly question: Question;
    readonly page: Page;
    readonly kind: Problem['kind'];
    readonly message: Text | null;
}

/** What happened on Next. */
export type Move =
    | { readonly moved: true; readonly page: Page | null }
    | { readonly moved: false; readonly reason: 'problems'; readonly problems: readonly FieldProblem[] }
    /** The last entry of a repeat is done: ask whether to add another, then `add` or `next({ leave })`. */
    | { readonly moved: false; readonly reason: 'add_another'; readonly repeat: Repeat };

export interface OutlineItem {
    readonly node: AnyFormNode;
    readonly page: Page;
    readonly depth: number;
}

export interface Summary {
    readonly answered: number;
    readonly notRelevant: number;
    readonly leftBlank: number;
    readonly problems: number;
}

// ---- Records ----

export interface Draft {
    /** All answers, also those hidden or set aside at the moment. Only for reopening here; never send it. */
    readonly xml: string;
    /** Path of the page the person was on; null at the end of the form. */
    readonly at: string | null;
    readonly language: string;
    readonly files: readonly SessionFile[];
}

/** A rule of the form that could not be worked out: the form's fault, not the person's. */
export interface CalculationError {
    /** Of the question, group or entry, or of a field that nobody is asked for. */
    readonly path: string;
    readonly reason: string;
}

export interface Finished {
    readonly xml: string;
    readonly instanceId: string;
    readonly instanceName: string | null;
    readonly files: readonly SessionFile[];
    /** Names in the record whose files this device does not have. */
    readonly missingFiles: readonly string[];
    readonly errors: readonly CalculationError[];
}

export type FinaliseResult =
    | { readonly ok: true; readonly record: Finished }
    | { readonly ok: false; readonly problems: readonly FieldProblem[] };

/** What the person did, for an audit log. No answers are in it, only that one changed. */
export type SessionEvent =
    | { readonly type: 'open'; readonly at: number; readonly mode: SessionMode }
    | { readonly type: 'page'; readonly at: number; readonly page: Page | null }
    | { readonly type: 'language'; readonly at: number; readonly language: string }
    | { readonly type: 'change'; readonly at: number; readonly question: Question }
    | { readonly type: 'add' | 'remove'; readonly at: number; readonly path: string }
    | { readonly type: 'problems'; readonly at: number; readonly count: number }
    | { readonly type: 'finalise'; readonly at: number };

/**
 * `new`: a record from scratch, or from a draft. `edit`: a change to a finished record, which gets a new ID and
 * points to the old one. `view`: a finished record that nothing can change. `preview`: as `new`, to try a form.
 */
export type SessionMode = 'new' | 'edit' | 'view' | 'preview';

export interface SessionOptions {
    readonly mode: SessionMode;
    /** What `save` gave earlier: goes on from there, in every mode. */
    readonly draft?: Pick<Draft, 'xml'> & Partial<Draft>;
    /** A finished record, for `edit` and `view`. */
    readonly record?: { readonly xml: string; readonly files?: readonly SessionFile[] };
    readonly language?: string;
    readonly user?: { readonly name?: string; readonly email?: string; readonly phone?: string };
    /** Goes into `deviceid` fields. */
    readonly device?: string;
    /** The record has a random ID also where the form makes one from an answer. Goes with its drafts as well. */
    readonly randomId?: boolean;
    /** The time in milliseconds; for tests. */
    readonly now?: () => number;
    /** First answers for a new record, by field: `{ 'hh/village': 'North' }`. Written as in the ODK format. */
    readonly prefill?: Readonly<Record<string, string>>;
    /** `screens`: ODK Collect's way, one question at a time. `single`: the whole form on one page. */
    readonly layout?: 'screens' | 'single';
    /** For forms that take the place in the background. Resolves to null when there is none. */
    readonly location?: () => Promise<GeoPoint | null>;
    readonly onEvent?: (event: SessionEvent) => void;
}

/** One record being filled in, changed or looked at. */
export interface FormSession {
    readonly mode: SessionMode;
    readonly nodes: readonly FormNode[];
    readonly language: string;
    setLanguage(name: string): void;

    /** The pages that apply now, without the end of the form. */
    readonly pages: readonly Page[];
    /** Null at the end of the form, where the person reviews and finalises. */
    readonly page: Page | null;
    readonly isFirst: boolean;
    /** Checks the page and goes on. `leave` answers "no" to adding another entry to that repeat. */
    next(options?: { leave?: Repeat }): Move;
    /** Goes back without checking. False on the first page. */
    previous(): boolean;
    /** Goes to a question, group or entry, a page, a path or field, or the end of the form. No checks. */
    goTo(target: AnyFormNode | Page | string | 'end'): boolean;
    find(path: string): AnyFormNode | null;

    readonly outline: readonly OutlineItem[];
    readonly summary: Summary;
    /** Share of the pages passed, from 0 to 1. */
    readonly progress: number;
    /** All problems in the form now, in its order, whether shown or not. */
    readonly problems: readonly FieldProblem[];
    /** Rules that cannot be worked out now. They hold nobody up, so the screens have to tell of them. */
    readonly errors: readonly CalculationError[];

    /** Everything needed to go on later. */
    save(): Draft;
    /** Checks the whole form and, if it is right, gives the record to send. */
    finalise(): Promise<FinaliseResult>;
    /** Puts a file in a field no question asks for, such as `meta/audit`. Null takes it out. */
    attach(field: string, file: Blob | null, name?: string): void;
    /** Frees memory. The session cannot be used afterwards. */
    close(): void;
}

// ---- Forms ----

/** ODK's audit settings for the form, for the app that keeps the log. */
export interface AuditSettings {
    readonly field: string;
    readonly locationPriority: string | null;
    readonly locationMinInterval: number | null;
    readonly locationMaxAge: number | null;
    readonly trackChanges: boolean;
    readonly identifyUser: boolean;
    readonly trackChangesReasons: string | null;
}

export interface FormDefinition {
    readonly id: string;
    readonly version: string;
    readonly title: string;
    readonly languages: readonly Language[];
    /** The XLSForm `style` setting: `pages` and `theme-grid`, for the web form. */
    readonly style: { readonly pages: boolean; readonly grid: boolean };
    readonly audit: AuditSettings | null;
    /** Field and quality for sound recorded while the form is open. */
    readonly recordAudio: { readonly field: string; readonly quality: string | null } | null;
    /** The form's own ODK encryption key, which the app does not use by itself. */
    readonly encryptionKey: string | null;
    /** Whether the form takes the place without asking a question. */
    readonly usesLocation: boolean;
    readonly usesLastSaved: boolean;
    /** The record that `last-saved` refers to, for sessions started from now on. */
    setLastSaved(xml: string | null): void;
}

export interface LoadFormOptions {
    readonly xform: string;
    /** Gives a file that came with the form: lists as text or blob. Reject, or give null, when it is missing. */
    readonly attachments?: (name: string) => Promise<Blob | string | null>;
    /** The last finalised record of this form on this device. */
    readonly lastSaved?: string | null;
}
