// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { parseAppearance } from './appearance';
import { FormError } from './errors';
import type { Appearance, QuestionType, Settings } from './types';
import { childElements, firstChild, ODK, OPENROSA } from './xml';

type ControlName = 'input' | 'select1' | 'select' | 'rank' | 'range' | 'upload' | 'trigger';

export const CONTROLS: ReadonlySet<string> = new Set<string>([
    'input',
    'select1',
    'select',
    'rank',
    'range',
    'upload',
    'trigger',
]);

/**
 * One element of the form's body. The engine arranges its nodes by the data model; people see them in the order
 * and grouping of the body, so that is what pages and the outline are built from.
 */
export interface LayoutItem {
    readonly kind: 'group' | 'repeat' | 'control';
    /** Null for a group that only holds things together on the screen. */
    readonly ref: string | null;
    readonly appearance: Appearance;
    /** A label the engine does not know of, because its group has no node: literal, or per language. */
    readonly ownLabel: string | ReadonlyMap<string, string> | null;
    readonly children: readonly LayoutItem[];
    readonly control: ControlFacts | null;
    /** For a repeat whose number of entries follows another field. */
    readonly countRef: string | null;
    readonly number: { readonly section: number | null; readonly question: number | null };
}

export interface ControlFacts {
    readonly element: ControlName;
    readonly type: QuestionType;
    readonly settings: Settings;
    /** Read-only whatever the answers are: a note. */
    readonly isNote: boolean;
}

export type Binds = ReadonlyMap<string, Element>;

function numberIn(
    element: Element | undefined,
    name: string,
    namespace: string | null = null,
): number | null {
    const text = element?.getAttributeNS(namespace, name)?.trim();
    if (!text) return null;
    const n = Number(text);
    return Number.isFinite(n) ? n : null;
}

const INPUT_TYPES: Record<string, QuestionType> = {
    int: 'integer',
    decimal: 'decimal',
    date: 'date',
    time: 'time',
    dateTime: 'datetime',
    geopoint: 'geopoint',
    geotrace: 'geotrace',
    geoshape: 'geoshape',
    barcode: 'barcode',
};

function questionType(element: Element, bind: Element | undefined): QuestionType {
    switch (element.localName) {
        case 'select1':
            return 'select_one';
        case 'select':
            return 'select_multiple';
        case 'rank':
            return 'rank';
        case 'range':
            return 'range';
        case 'trigger':
            return 'acknowledge';
        case 'upload': {
            const media = element.getAttribute('mediatype') ?? '';
            const family = /^(image|audio|video)\//.exec(media)?.[1];
            return (family as 'image' | 'audio' | 'video' | undefined) ?? 'file';
        }
        default:
            return INPUT_TYPES[localType(bind)] ?? 'text';
    }
}

/** `xsd:int` and `int` are the same type. */
export function localType(bind: Element | undefined): string {
    const type = bind?.getAttribute('type')?.trim() ?? '';
    return type.slice(type.indexOf(':') + 1);
}

function settingsOf(element: Element, bind: Element | undefined): Settings {
    const autoplay = element.getAttribute('autoplay');
    const isRange = element.localName === 'range';
    return {
        rows: numberIn(element, 'rows'),
        accuracyThreshold: numberIn(element, 'accuracyThreshold'),
        unacceptableAccuracyThreshold: numberIn(element, 'unacceptableAccuracyThreshold'),
        allowMockAccuracy: bind?.getAttributeNS(ODK, 'allow-mock-accuracy') === 'true',
        maxPixels: numberIn(bind, 'max-pixels', OPENROSA),
        quality: bind?.getAttributeNS(ODK, 'quality') ?? null,
        incremental: element.getAttribute('incremental') === 'true',
        autoplay: autoplay === 'audio' || autoplay === 'video' ? autoplay : null,
        accept: element.getAttribute('accept') ?? element.getAttribute('mediatype'),
        range: isRange
            ? {
                  start: numberIn(element, 'start') ?? 0,
                  end: numberIn(element, 'end') ?? 10,
                  step: Math.abs(numberIn(element, 'step') ?? 1) || 1,
                  tickInterval: numberIn(element, 'tick-interval', ODK),
                  placeholder: numberIn(element, 'placeholder', ODK),
                  ticks: [],
              }
            : null,
    };
}

function appearanceOf(...elements: (Element | null)[]): Appearance {
    const words = elements.map((e) => {
        const intent = e?.getAttribute('intent');
        return `${e?.getAttribute('appearance') ?? ''} ${intent?.startsWith('ex:') ? intent : ''}`;
    });
    return parseAppearance(words.join(' ').trim());
}

type Translations = ReadonlyMap<string, ReadonlyMap<string, string>>;

/** The plain texts of the form's translations: text ID, then language, then words. */
function translations(model: Element): Translations {
    const all = new Map<string, Map<string, string>>();
    const itext = firstChild(model, 'itext');
    for (const translation of itext ? childElements(itext, 'translation') : []) {
        const language = translation.getAttribute('lang') ?? '';
        for (const text of childElements(translation, 'text')) {
            const id = text.getAttribute('id') ?? '';
            const plain = childElements(text, 'value').find((v) => !v.hasAttribute('form'));
            if (!plain) continue;
            const byLanguage = all.get(id) ?? new Map<string, string>();
            all.set(id, byLanguage.set(language, plain.textContent ?? ''));
        }
    }
    return all;
}

function ownLabel(group: Element, model: Element): LayoutItem['ownLabel'] {
    const label = firstChild(group, 'label');
    if (!label) return null;
    const id = /jr:itext\(\s*(['"])(.*?)\1\s*\)/.exec(label.getAttribute('ref') ?? '')?.[2];
    if (id === undefined) return label.textContent?.trim() || null;
    return translations(model).get(id) ?? null;
}

interface Counter {
    section: number | null;
    question: number;
}

class LayoutReader {
    private readonly seen = new Set<string>();
    private sections = 0;

    constructor(
        private readonly model: Element,
        private readonly binds: Binds,
        private readonly counts: ReadonlyMap<string, string>,
    ) {}

    read(body: Element): LayoutItem[] {
        const loose: Counter = { section: null, question: 0 };
        return childElements(body).flatMap((e) => this.item(e, loose, true));
    }

    private item(element: Element, counter: Counter, top: boolean): LayoutItem[] {
        const name = element.localName;
        if (CONTROLS.has(name)) return [this.control(element, counter)];
        if (name !== 'group' && name !== 'repeat') return [];
        const inside: Counter = top ? { section: ++this.sections, question: 0 } : counter;
        const number = { section: inside.section, question: null };

        const repeat = name === 'repeat' ? element : this.onlyRepeat(element);
        if (repeat) {
            const wrapper = repeat === element ? null : element;
            const ref = repeat.getAttribute('nodeset')?.trim() ?? '';
            return [
                {
                    kind: 'repeat',
                    ref,
                    appearance: appearanceOf(wrapper, repeat),
                    ownLabel: null,
                    children: this.children(repeat, inside),
                    control: null,
                    countRef: this.counts.get(ref) ?? null,
                    number,
                },
            ];
        }
        const ref = (element.getAttribute('ref') ?? element.getAttribute('nodeset'))?.trim() || null;
        return [
            {
                kind: 'group',
                ref,
                appearance: appearanceOf(element),
                ownLabel: ref === null ? ownLabel(element, this.model) : null,
                children: this.children(element, inside),
                control: null,
                countRef: null,
                number,
            },
        ];
    }

    /** A repeat is written as a group around a `repeat`; the two are one thing to the person. */
    private onlyRepeat(group: Element): Element | null {
        const inside = childElements(group).filter((e) => e.localName !== 'label' && e.localName !== 'hint');
        const [repeat] = inside;
        if (inside.length !== 1 || repeat?.localName !== 'repeat') return null;
        const ref = group.getAttribute('ref')?.trim();
        return !ref || ref === repeat.getAttribute('nodeset')?.trim() ? repeat : null;
    }

    private children(element: Element, counter: Counter): LayoutItem[] {
        return childElements(element).flatMap((e) => this.item(e, counter, false));
    }

    private control(element: Element, counter: Counter): LayoutItem {
        const ref = element.getAttribute('ref')?.trim() ?? '';
        const field = ref.split('/').slice(2).join('/');
        if (this.seen.has(ref)) throw new FormError('form_duplicate_question', { field });
        this.seen.add(ref);
        const bind = this.binds.get(ref);
        const isNote = element.localName === 'input' && isAlways(bind?.getAttribute('readonly'));
        const appearance = appearanceOf(element);
        const isAsked = !isNote && appearance.list !== 'labels';
        return {
            kind: 'control',
            ref,
            appearance,
            ownLabel: null,
            children: [],
            control: {
                element: element.localName as ControlName,
                type: questionType(element, bind),
                settings: settingsOf(element, bind),
                isNote,
            },
            countRef: null,
            number: { section: counter.section, question: isAsked ? ++counter.question : null },
        };
    }
}

function isAlways(expression: string | null | undefined): boolean {
    return /^\s*true\s*\(\s*\)\s*$/.test(expression ?? '');
}

/** `counts` gives, for a repeat whose number of entries follows a field, that field. */
export function readLayout(
    body: Element,
    model: Element,
    binds: Binds,
    counts: ReadonlyMap<string, string>,
): LayoutItem[] {
    return new LayoutReader(model, binds, counts).read(body);
}
