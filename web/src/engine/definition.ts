// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import {
    loadForm as loadEngineForm,
    type FetchFormAttachment,
    type FormInstanceConfig,
    type InstantiableLoadFormResult,
    type RootNode,
} from '@getodk/xforms-engine';
import { markRaw } from 'vue';
import { Batch } from './batch';
import { takeAside, withOwnId } from './draft';
import { FormError, fromEngine } from './errors';
import { EXTERNAL_LISTS, mixList, withOneLabel } from './itemsets';
import { teachEngine } from './library';
import { lostIn, Offers, type Gone, type Provider } from './offers';
import { prepare, type PreparedForm } from './prepare';
import { Session } from './session';
import { fileName } from './text';
import type {
    FormDefinition,
    FormSession,
    GeoPoint,
    Language,
    LoadFormOptions,
    SessionOptions,
} from './types';
import { metaIn, parseXml } from './xml';

const LIST_TYPES: readonly [RegExp, string][] = [
    [/\.csv$/i, 'text/csv'],
    [/\.xml$/i, 'text/xml'],
    [/\.(?:geo)?json$/i, 'application/geo+json'],
];

/** The engine keeps the memory of closed records until its form is loaded anew. After so many, that is done. */
const CLOSED_BEFORE_RELOAD = 4;

type Attachments = NonNullable<LoadFormOptions['attachments']>;

/** Gives the engine the form's lists, and remembers why one could not be had. */
function listsFrom(form: PreparedForm, attachments: Attachments, failures: FormError[]): FetchFormAttachment {
    const language = form.languages.find((l) => l.isDefault)?.name ?? '';
    const fetch = async (name: string): Promise<string | null> => {
        try {
            const file = await attachments(name);
            const text = typeof file === 'string' ? file : ((await file?.text()) ?? null);
            if (text === null) return null;
            // The engine puts an XML list inside another document, where a declaration may not stand.
            if (/\.xml$/i.test(name))
                return new XMLSerializer().serializeToString(parseXml(text).documentElement);
            return text.replace(/^\uFEFF/, '');
        } catch (e) {
            const reason = e instanceof Error ? e.message : String(e);
            failures.push(new FormError('form_file_unreadable', { name, reason }, e));
            return null;
        }
    };
    return async (address) => {
        const asked = fileName(address.href);
        const mixed = form.mixedLists.get(asked);
        const name = mixed?.file ?? asked;
        let text = await fetch(name);
        if (text !== null && mixed) text = mixList(text, mixed);
        if (text !== null && name === EXTERNAL_LISTS) text = withOneLabel(text, language);
        if (text === null) failures.push(new FormError('form_file_missing', { name }));
        const type = LIST_TYPES.find(([pattern]) => pattern.test(name))?.[1];
        return new Response(text, {
            status: text === null ? 404 : 200,
            headers: type ? { 'Content-Type': type } : {},
        });
    };
}

/** One version of the form in the engine: for filling in, for correcting, or for looking at, without calculations. */
class EngineForm {
    private closed = 0;
    private result: InstantiableLoadFormResult | null = null;
    private loadedWith: string | null = null;

    /** `lastSaved` gives the record that the form's `last-saved` refers to at this moment. */
    constructor(
        readonly form: PreparedForm,
        private readonly attachments: Attachments,
        private readonly lastSaved: () => string | null,
    ) {}

    async load(): Promise<InstantiableLoadFormResult> {
        const failures: FormError[] = [];
        const last = this.form.usesLastSaved ? this.lastSaved() : null;
        try {
            await teachEngine();
            const result = await loadEngineForm(this.form.xml, {
                fetchFormAttachment: listsFrom(this.form, this.attachments, failures),
                ...(last === null ? {} : { lastSavedXml: last }),
            });
            if (result.status === 'failure') throw result.error;
            this.result = result;
            this.loadedWith = last;
            this.closed = 0;
            return result;
        } catch (e) {
            throw failures[0] ?? fromEngine(e);
        }
    }

    /** Records that are open keep the form they were opened with, so loading it anew does not touch them. */
    async use(): Promise<InstantiableLoadFormResult> {
        const isStale = this.form.usesLastSaved && this.lastSaved() !== this.loadedWith;
        const isFresh = !isStale && this.closed < CLOSED_BEFORE_RELOAD;
        return this.result && isFresh ? this.result : this.load();
    }

    leave(): void {
        this.closed++;
    }
}

function locationText(point: GeoPoint | null): string {
    return point ? [point.lat, point.lon, point.alt ?? 0, point.acc ?? 0].join(' ') : '';
}

/** No place is an ordinary outcome: refused, switched off, indoors. The field then stays empty. */
async function placeOf({ location }: SessionOptions): Promise<string> {
    return locationText((await location?.().catch(() => null)) ?? null);
}

function configOf(options: SessionOptions, offers: Offers, batch: Batch): FormInstanceConfig {
    const { user, device, prefill } = options;
    const preload = {
        ...(device === undefined ? {} : { deviceID: device }),
        ...(user?.name === undefined ? {} : { username: user.name }),
        ...(user?.email === undefined ? {} : { email: user.email }),
        ...(user?.phone === undefined ? {} : { phoneNumber: user.phone }),
    };
    // The one object that the engine hands on to every question as it is, so it carries the offers as well.
    const provider: Provider = { getLocation: () => placeOf(options), offers };
    return {
        stateFactory: batch.stateFactory,
        preloadProperties: preload,
        ...(prefill ? { instanceDefaults: { ...prefill } } : {}),
        geolocationProvider: provider,
    };
}

export class LoadedForm implements FormDefinition {
    readonly id: string;
    readonly version: string;
    readonly title: string;
    readonly languages: readonly Language[];
    readonly style: FormDefinition['style'];
    readonly audit: FormDefinition['audit'];
    readonly recordAudio: FormDefinition['recordAudio'];
    readonly encryptionKey: string | null;
    readonly usesLocation: boolean;
    readonly usesLastSaved: boolean;

    private readonly attachments: Attachments;
    private readonly fill: EngineForm;
    private correct: EngineForm | null = null;
    private view: EngineForm | null = null;
    private lastSaved: string | null;

    private constructor(private readonly options: LoadFormOptions) {
        const form = prepare(options.xform, 'fill');
        this.id = form.id;
        this.version = form.version;
        this.title = form.title;
        this.languages = form.languages;
        this.style = form.style;
        this.audit = form.audit;
        this.recordAudio = form.recordAudio;
        this.encryptionKey = form.encryptionKey;
        this.usesLocation = form.usesLocation;
        this.usesLastSaved = form.usesLastSaved;
        this.attachments = options.attachments ?? (() => Promise.resolve(null));
        this.lastSaved = options.lastSaved ?? null;
        this.fill = new EngineForm(form, this.attachments, () => this.lastSaved);
        markRaw(this);
    }

    static async load(options: LoadFormOptions): Promise<LoadedForm> {
        try {
            const form = new LoadedForm(options);
            await form.fill.load();
            return form;
        } catch (e) {
            throw fromEngine(e);
        }
    }

    setLastSaved(xml: string | null): void {
        this.lastSaved = xml;
    }

    async open(options: SessionOptions): Promise<FormSession> {
        const existing = options.draft ?? options.record;
        if (existing) this.mustBelong(existing.xml);
        const engineForm = this.formFor(options);
        const result = await engineForm.use();
        try {
            const offers = new Offers(engineForm.form.ownTexts, options.mode);
            const batch = new Batch();
            const { xml, aside } = options.draft
                ? takeAside(withOwnId(options.draft.xml))
                : { xml: options.record?.xml ?? '', aside: {} };
            return new Session({
                form: engineForm.form,
                root: await start(result, configOf(options, offers, batch), options, offers, xml),
                offers,
                batch,
                aside,
                options,
                formFile: (name) => this.formFile(name),
                place: () => placeOf(options),
                onClose: () => engineForm.leave(),
            });
        } catch (e) {
            engineForm.leave();
            throw fromEngine(e);
        }
    }

    private formFor({ mode, draft, randomId }: SessionOptions): EngineForm {
        const { xform } = this.options;
        if (mode === 'view')
            return (this.view ??= new EngineForm(prepare(xform, 'view'), this.attachments, () => null));
        // A form can take the ID from a field that stays as it was. The ID of a correction is never one from before.
        const isCorrection = draft ? () => metaIn(draft.xml, 'deprecatedID') !== null : () => mode === 'edit';
        if (!this.fill.form.givesId || !(randomId || isCorrection())) return this.fill;
        const lastSaved = () => this.lastSaved;
        return (this.correct ??= new EngineForm(prepare(xform, 'correct'), this.attachments, lastSaved));
    }

    private mustBelong(xml: string): void {
        const { documentElement: root } = parseXml(xml, { malformed: 'record_not_xml' });
        const found = root.getAttribute('id') ?? root.localName;
        if (found !== this.id) throw new FormError('record_wrong_form', { found, expected: this.id });
    }

    private async formFile(name: string): Promise<Blob> {
        const file = await this.attachments(name);
        if (file === null) throw new FormError('form_file_missing', { name });
        return typeof file === 'string' ? new Blob([file]) : file;
    }
}

async function start(
    result: InstantiableLoadFormResult,
    config: FormInstanceConfig,
    options: SessionOptions,
    offers: Offers,
    /** The record to go on with, or "" for a new one. */
    xml: string,
): Promise<RootNode> {
    if (xml === '') return result.createInstance(config).root;
    const input = {
        inputType: 'FORM_INSTANCE_INPUT_RESOLVABLE',
        resolveInstance: () => xml,
        // The session keeps the files. The engine would read them all into memory.
        attachments: new Map(),
    } as const;
    const isNewVersion = options.mode === 'edit' && !options.draft;
    const lost = new Map<string, Gone>();
    offers.take((path) => lost.get(path));
    // Once more for answers that are not in their lists, and again for those that only then have a question.
    for (;;) {
        const { root } = await (isNewVersion
            ? result.editInstance(input, config)
            : result.restoreInstance(input, config));
        const more = Array.from(lostIn(root)).filter(([path]) => !lost.has(path));
        if (more.length === 0) {
            offers.settle();
            return root;
        }
        for (const [path, gone] of more) lost.set(path, gone);
    }
}
