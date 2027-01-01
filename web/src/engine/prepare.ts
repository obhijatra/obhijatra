// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { FormError } from './errors';
import {
    canGiveNumber,
    canSayYesOrNo,
    FROM_QUESTION,
    keepingDraws,
    RuleWriter,
    unknownFunctions,
    wrongPattern,
    type FieldFacts,
    type FormFacts,
    type Purpose,
} from './functions';
import { ITEXT_ID, takeItems, takeQuery, takeSearch, type MixedList } from './itemsets';
import { localType, readLayout, type Binds, type LayoutItem } from './layout';
import { parseAppearance } from './appearance';
import { HOLDS_NUMBER } from './reading';
import { takeTriggers, type Triggers } from './triggers';
import type { AuditSettings, FormDefinition, Language } from './types';
import { childElements, firstChild, JAVAROSA, ODK, OPENROSA, parseXml, serialiseXml, XFORMS } from './xml';
import {
    parseExpression,
    resolvePath,
    takesOtherWays,
    withShortSteps,
    writeExpression,
    type Expression,
} from './xpath';

/**
 * Before the browser engine sees a form, what it cannot do but can be said in another way is rewritten here, and
 * what it does not tell its users is read from the form directly.
 */
export interface PreparedForm {
    readonly xml: string;
    readonly id: string;
    readonly version: string;
    readonly title: string;
    readonly languages: readonly Language[];
    readonly rootName: string;
    readonly layout: readonly LayoutItem[];
    readonly style: FormDefinition['style'];
    readonly audit: AuditSettings | null;
    readonly recordAudio: FormDefinition['recordAudio'];
    readonly encryptionKey: string | null;
    readonly usesLocation: boolean;
    readonly usesLastSaved: boolean;
    /** Lists the engine asks for that are not files as they stand, by the name it asks for. */
    readonly mixedLists: ReadonlyMap<string, MixedList>;
    readonly triggers: Triggers;
    /** IDs of texts for choices that show an answer from the entry in which the question stands. */
    readonly ownTexts: ReadonlySet<string>;
    /** Whether the form itself says what the ID of a record is. */
    readonly givesId: boolean;
}

interface Parts {
    readonly doc: Document;
    readonly model: Element;
    readonly body: Element;
    readonly root: Element;
    readonly binds: Map<string, Element>;
}

function partsOf(doc: Document): Parts {
    const html = doc.documentElement;
    const head = firstChild(html, 'head');
    const body = firstChild(html, 'body');
    const model = head && firstChild(head, 'model');
    const instance = model && firstChild(model, 'instance');
    const root = instance?.firstElementChild;
    const missing = !model ? 'the model' : !root ? 'the main instance' : !body ? 'the body' : null;
    if (missing || !model || !root || !body) throw new FormError('form_incomplete', { what: missing ?? '' });
    if (!root.getAttribute('id')?.trim()) throw new FormError('form_incomplete', { what: 'the form ID' });
    const binds = new Map<string, Element>();
    for (const bind of childElements(model, 'bind')) {
        const nodeset = bind.getAttribute('nodeset')?.trim();
        if (nodeset) binds.set(nodeset, bind);
    }
    return { doc, model, body, root, binds };
}

function languagesOf(model: Element): Language[] {
    const itext = firstChild(model, 'itext');
    const translations = itext ? childElements(itext, 'translation') : [];
    const byDefault = translations.findIndex((t) => t.hasAttribute('default'));
    return translations.map((t, i) => {
        const name = t.getAttribute('lang') ?? '';
        const tag = /\(([A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8})*)\)\s*$/.exec(name)?.[1] ?? null;
        return { name, tag, isDefault: i === Math.max(byDefault, 0) };
    });
}

function field(ref: string): string {
    return ref.split('/').slice(2).join('/');
}

/** Takes styles away that the engine would act on: the pages are made here, not there. */
function takeStyle(body: Element): PreparedForm['style'] {
    const words = (body.getAttribute('class') ?? '').split(/\s+/).filter(Boolean);
    const rest = words.filter((w) => w !== 'pages');
    if (rest.length !== words.length) body.setAttribute('class', rest.join(' '));
    return { pages: words.includes('pages'), grid: words.some((w) => w.startsWith('theme-grid')) };
}

/**
 * The engine does not know `big-image` and would read it out as part of the label. So the larger picture travels
 * behind the address of the small one, where `mediaOf` finds it: each text and each language has its own.
 */
function joinBigImages(model: Element): void {
    for (const large of Array.from(model.getElementsByTagNameNS(XFORMS, 'value'))) {
        if (large.getAttribute('form') !== 'big-image') continue;
        const small = childElements(large.parentElement!, 'value').find(
            (v) => v.getAttribute('form') === 'image',
        );
        small?.append('#', ...Array.from(large.childNodes));
        large.remove();
    }
}

function takeEncryptionKey(model: Element): string | null {
    const submission = firstChild(model, 'submission');
    const key = submission?.getAttribute('base64RsaPublicKey')?.trim() || null;
    submission?.removeAttribute('base64RsaPublicKey');
    return key;
}

function readAudit(binds: Binds, root: Element): AuditSettings | null {
    const audit = Array.from(root.getElementsByTagNameNS('*', 'audit')).find(
        (e) => e.parentElement?.localName === 'meta' && e.parentElement.parentElement === root,
    );
    if (!audit) return null;
    const ref = `/${root.nodeName}/${audit.parentElement?.nodeName}/${audit.nodeName}`;
    const bind = binds.get(ref);
    const setting = (name: string) => bind?.getAttributeNS(ODK, name)?.trim() || null;
    const seconds = (name: string) => {
        const text = setting(name);
        return text !== null && Number.isFinite(Number(text)) ? Number(text) : null;
    };
    return {
        field: field(ref),
        locationPriority: setting('location-priority'),
        locationMinInterval: seconds('location-min-interval'),
        locationMaxAge: seconds('location-max-age'),
        trackChanges: setting('track-changes') === 'true',
        identifyUser: setting('identify-user') === 'true',
        trackChangesReasons: setting('track-changes-reasons'),
    };
}

function readRecordAudio(doc: Document): PreparedForm['recordAudio'] {
    const [action] = Array.from(doc.getElementsByTagNameNS(ODK, 'recordaudio'));
    const ref = action?.getAttribute('ref')?.trim();
    return action && ref
        ? { field: field(ref), quality: action.getAttributeNS(ODK, 'quality') || null }
        : null;
}

function rename(element: Element, name: string): Element {
    const other = element.ownerDocument.createElementNS(XFORMS, name);
    for (const a of Array.from(element.attributes)) other.setAttributeNodeNS(a.cloneNode() as Attr);
    other.append(...Array.from(element.childNodes));
    element.replaceWith(other);
    return other;
}

function addWord(element: Element, word: string): void {
    element.setAttribute('appearance', `${element.getAttribute('appearance') ?? ''} ${word}`.trim());
}

/** Questions the engine reads as something else, or not at all. Gives the lists that have to be put together. */
function rewriteControls({ body, model }: Parts): Map<string, MixedList> {
    const mixed = new Map<string, MixedList>();
    for (const secret of Array.from(body.getElementsByTagNameNS(XFORMS, 'secret'))) {
        addWord(rename(secret, 'input'), 'masked');
    }
    const refuse = (control: Element, wording: string) => {
        const name = field(control.getAttribute('ref')?.trim() ?? '');
        throw new FormError('form_unusable', { reason: `the choices of "${name}" use ${wording}` });
    };
    for (const input of Array.from(body.getElementsByTagNameNS(XFORMS, 'input'))) {
        const query = input.getAttribute('query');
        if (query !== null && !takeQuery(input, model, query)) refuse(input, query);
    }
    for (const name of ['select1', 'select'] as const) {
        for (const select of Array.from(body.getElementsByTagNameNS(XFORMS, name))) {
            const { search } = parseAppearance(select.getAttribute('appearance') ?? '');
            if (search !== null && !takeSearch(select, model, search, mixed)) refuse(select, search);
        }
    }
    for (const name of ['select1', 'select', 'rank'] as const) {
        const everywhere = body.getElementsByTagNameNS(name === 'rank' ? ODK : XFORMS, name);
        for (const control of Array.from(everywhere)) takeItems(control, model);
    }
    return mixed;
}

const TYPES: Record<string, string> = {
    integer: 'int',
    long: 'int',
    double: 'decimal',
    float: 'decimal',
};

/** The type the engine needs for this control; it refuses a form where the two do not go together. */
function typeFor(control: Element, type: string): string {
    switch (control.localName) {
        case 'select1':
        case 'select':
        case 'rank':
        case 'trigger':
            return 'string';
        case 'upload':
            return 'binary';
        case 'range':
            if (type === 'int' || type === 'decimal') return type;
            return ['start', 'end', 'step'].some((a) => control.getAttribute(a)?.includes('.'))
                ? 'decimal'
                : 'int';
        default:
            return type;
    }
}

function rewriteTypes({ doc, model, body, binds }: Parts): void {
    for (const bind of binds.values()) {
        const type = TYPES[localType(bind)];
        if (type) bind.setAttribute('type', type);
    }
    for (const control of Array.from(body.getElementsByTagName('*'))) {
        const ref = control.getAttribute('ref')?.trim();
        if (!ref || !['select1', 'select', 'rank', 'trigger', 'upload', 'range'].includes(control.localName))
            continue;
        let bind = binds.get(ref);
        const type = typeFor(control, localType(bind));
        if (!bind) {
            bind = doc.createElementNS(XFORMS, 'bind');
            bind.setAttribute('nodeset', ref);
            model.append(bind);
            binds.set(ref, bind);
        }
        if (localType(bind) !== type) bind.setAttribute('type', type);
    }
}

function hasNode(root: Element, path: string): boolean {
    const [first, ...steps] = path.split('/').slice(1);
    if (first !== root.nodeName) return false;
    let at: Element | undefined = root;
    for (const step of steps) at = at && Array.from(at.children).find((c) => c.nodeName === step);
    return at !== undefined;
}

/**
 * The engine never takes entries away when a counted repeat shrinks. The count is therefore kept here: the engine
 * sees a repeat that people add to, and the session adds and removes. Gives each repeat's field with the count.
 */
function takeCounts({ body, root }: Parts): Map<string, string> {
    const counts = new Map<string, string>();
    for (const repeat of Array.from(body.getElementsByTagNameNS(XFORMS, 'repeat'))) {
        const ref = repeat.getAttribute('nodeset')?.trim() ?? '';
        const count = resolvePath(ref, repeat.getAttributeNS(JAVAROSA, 'count')?.trim() || '.');
        if (count === ref || !hasNode(root, count)) continue;
        counts.set(ref, count);
        repeat.removeAttributeNS(JAVAROSA, 'count');
        repeat.removeAttributeNS(JAVAROSA, 'noAddRemove');
    }
    return counts;
}

/** The question, group or repeat around a part of the form, or ''. */
function around(element: Element): string {
    const control = element.closest('[ref^="/"], [nodeset^="/"]');
    return (control?.getAttribute('ref') ?? control?.getAttribute('nodeset') ?? '').trim();
}

/** The field that an action of the form fills in. It can be told as seen from the question that it belongs to. */
function targetOf(action: Element, { binds, root }: Parts): string {
    const ref = action.getAttribute('ref')?.trim();
    if (ref) {
        const path = ref.replace(/^current\(\)\//, '');
        // The engine finds its way through anything else, such as a condition.
        if (/[()[\]]/.test(path)) return ref;
        return resolvePath(around(action.parentElement!) || `/${root.nodeName}`, path);
    }
    const id = action.getAttribute('bind');
    if (id) for (const [nodeset, bind] of binds) if (bind.getAttribute('id') === id) return nodeset;
    return '';
}

/** Rules that decide something; what they give is yes or no. */
const DECISIONS = ['relevant', 'constraint', 'required', 'readonly'];

interface Rule {
    readonly attribute: Attr;
    readonly ref: string;
    readonly purpose: Purpose;
}

/** The texts of choices, by their IDs. */
function choiceTexts({ model }: Parts): Set<string> {
    const ids = Array.from(model.getElementsByTagNameNS('*', ITEXT_ID), (id) => id.textContent?.trim() ?? '');
    return new Set(ids);
}

/** Every expression in the form with the field it is about. */
function rulesOf(parts: Parts): Rule[] {
    const { doc, binds } = parts;
    const names = choiceTexts(parts);
    const rules: Rule[] = [];
    const add = (element: Element, name: string, ref: string, purpose: Purpose) => {
        const attribute = element.getAttributeNode(name);
        if (attribute) rules.push({ attribute, ref, purpose });
    };
    for (const [ref, bind] of binds) {
        add(bind, 'calculate', ref, 'fills');
        for (const name of DECISIONS) add(bind, name, ref, 'decides');
    }
    const owner = (element: Element): string => {
        const text = element.closest('text')?.getAttribute('id') ?? '';
        // pyxform names a text after its field: `/data/hh/name:label`.
        return text.startsWith('/') ? text.slice(0, text.lastIndexOf(':')) : around(element);
    };
    for (const output of Array.from(doc.getElementsByTagNameNS('*', 'output'))) {
        const purpose = names.has(output.closest('text')?.getAttribute('id') ?? '') ? 'names' : 'shows';
        for (const name of ['value', 'ref']) add(output, name, owner(output), purpose);
    }
    for (const set of Array.from(doc.getElementsByTagNameNS(XFORMS, 'itemset'))) {
        add(set, 'nodeset', around(set.parentElement ?? set), 'offers');
    }
    for (const action of Array.from(doc.getElementsByTagNameNS(XFORMS, 'setvalue'))) {
        add(action, 'value', targetOf(action, parts), 'fills');
    }
    return rules;
}

function parsed(text: string): Expression | null {
    try {
        return parseExpression(text);
    } catch {
        // The engine says best what is wrong with it, when the form is loaded.
        return null;
    }
}

/** What each field holds, by its path. What is calculated can come from another field that is calculated. */
function contentsOf(binds: Binds): (ref: string) => FieldFacts['content'] {
    const known = new Map<string, FieldFacts['content']>();
    const contentAt = (ref: string): FieldFacts['content'] => {
        const before = known.get(ref);
        if (before) return before;
        // For calculations that go round in a circle.
        known.set(ref, 'text');
        const bind = binds.get(ref);
        const calculation = bind?.getAttribute('calculate');
        const expression = calculation ? parsed(calculation) : null;
        const isNumber =
            ['int', 'decimal'].includes(localType(bind)) ||
            (expression && canGiveNumber(expression, ref, (field) => contentAt(field) === 'number'));
        const content = expression && canSayYesOrNo(expression) ? 'yes-no' : isNumber ? 'number' : 'text';
        known.set(ref, content);
        return content;
    };
    return contentAt;
}

function factsOf({ body, root, binds }: Parts, version: string): FormFacts {
    const fields = new Map<string, FieldFacts>();
    const contentAt = contentsOf(binds);
    const visit = (element: Element, ref: string) => {
        const bind = binds.get(ref);
        if (element.children.length === 0)
            fields.set(ref, { content: contentAt(ref), type: localType(bind) });
        for (const child of Array.from(element.children)) visit(child, `${ref}/${child.nodeName}`);
    };
    visit(root, `/${root.nodeName}`);
    const repeats = Array.from(body.getElementsByTagNameNS(XFORMS, 'repeat'));
    return { fields, version, repeats: new Set(repeats.map((r) => r.getAttribute('nodeset')?.trim() ?? '')) };
}

/** Writes the steps of a path in the short way, so that the rest need not know the long one. */
function shorten({ attribute }: Rule): void {
    const expression = parsed(attribute.value);
    if (!expression) return;
    const short = withShortSteps(expression);
    // The engine here could follow it, but the form would not open on Android.
    if (takesOtherWays(short)) throw new FormError('form_expression', { expression: attribute.value.trim() });
    attribute.value = writeExpression(short);
}

function rewriteRules(parts: Parts, version: string): void {
    const rules = rulesOf(parts);
    rules.forEach(shorten);
    const facts = factsOf(parts, version);
    const missing = new Set<string>();
    for (const [ref, bind] of parts.binds) {
        const { content = 'text' } = facts.fields.get(ref) ?? {};
        if (content !== 'text') bind.setAttribute(HOLDS_NUMBER, '');
    }
    for (const { attribute, ref, purpose } of rules) {
        if (!parsed(attribute.value)) continue;
        const writer = new RuleWriter(facts, ref);
        const written = writer.rewrite(attribute.value, purpose);
        for (const name of unknownFunctions(written)) missing.add(name);
        const wrong = wrongPattern(written);
        if (wrong) throw new FormError('form_pattern', { field: field(ref), ...wrong });
        if (purpose === 'names') attribute.value = writer.fromQuestion(written);
        else attribute.value = attribute.name === 'calculate' ? keepingDraws(written) : written;
    }
    if (missing.size > 0) {
        throw new FormError('form_function_missing', { functions: Array.from(missing).sort().join(', ') });
    }
}

/** Where a record has its ID, and the rule about it, which is made where the form has none. */
function recordIdOf({ doc, model, root, binds }: Parts): { ref: string; bind: Element } | null {
    for (const [ref, bind] of binds) {
        if (/^\/[^/]+\/(?:[^/:]+:)?meta\/(?:[^/:]+:)?instanceID$/.test(ref)) return { ref, bind };
    }
    const meta = firstChild(root, 'meta');
    const id = meta && firstChild(meta, 'instanceID');
    if (!id) return null;
    const ref = `/${root.nodeName}/${meta.nodeName}/${id.nodeName}`;
    const bind = doc.createElementNS(XFORMS, 'bind');
    bind.setAttribute('nodeset', ref);
    bind.setAttribute('type', 'string');
    model.append(bind);
    binds.set(ref, bind);
    return { ref, bind };
}

/**
 * Most forms leave the ID of a record to the app. Tells whether this one gives it itself, by a calculation or an
 * action: for a correction that is taken out, because it can take the ID from a field that stays as it was. An action
 * may never come to its turn, so there is always an ID before it.
 */
function giveId(parts: Parts, purpose: 'fill' | 'correct' | 'view'): boolean {
    const id = recordIdOf(parts);
    if (!id || purpose === 'view') return false;
    const actions = Array.from(parts.doc.getElementsByTagNameNS(XFORMS, 'setvalue')).filter(
        (action) => targetOf(action, parts) === id.ref,
    );
    const isOwn = id.bind.hasAttribute('calculate') || actions.length > 0;
    if (purpose === 'correct') {
        for (const action of actions) action.remove();
        id.bind.removeAttribute('calculate');
    }
    if (!id.bind.hasAttribute('calculate')) id.bind.setAttributeNS(JAVAROSA, 'jr:preload', 'uid');
    return isOwn;
}

function ownTexts(doc: Document): Set<string> {
    const outputs = Array.from(doc.getElementsByTagNameNS('*', 'output'));
    const own = outputs.filter((o) =>
        ['value', 'ref'].some((a) => o.getAttribute(a)?.includes(FROM_QUESTION)),
    );
    return new Set(own.map((o) => o.closest('text')?.getAttribute('id') ?? ''));
}

/**
 * For looking at a finished record: what is in it must be shown, not worked out again with today's date and
 * today's lists, so everything that writes a value is taken out.
 */
function freeze({ doc, binds }: Parts): void {
    for (const bind of binds.values()) {
        bind.removeAttribute('calculate');
        bind.removeAttributeNS(JAVAROSA, 'preload');
        bind.removeAttributeNS(JAVAROSA, 'preloadParams');
    }
    for (const [namespace, name] of [
        [XFORMS, 'setvalue'],
        [ODK, 'setgeopoint'],
    ] as const) {
        for (const action of Array.from(doc.getElementsByTagNameNS(namespace, name))) action.remove();
    }
}

export function prepare(xform: string, purpose: 'fill' | 'correct' | 'view'): PreparedForm {
    const parts = partsOf(parseXml(xform));
    const { doc, model, body, root, binds } = parts;
    const version = root.getAttribute('version') ?? root.getAttributeNS(OPENROSA, 'version') ?? '';
    const usesLocation = doc.getElementsByTagNameNS(ODK, 'setgeopoint').length > 0;
    const recordAudio = readRecordAudio(doc);
    const mixedLists = rewriteControls(parts);
    rewriteTypes(parts);
    rewriteRules(parts, version);
    // After the rules, whose meaning depends on what is calculated.
    if (purpose === 'view') freeze(parts);
    const givesId = giveId(parts, purpose);
    const triggers = takeTriggers(doc, (action) => targetOf(action, parts));
    const layout = readLayout(body, model, binds, takeCounts(parts));
    const style = takeStyle(body);
    joinBigImages(model);
    const encryptionKey = takeEncryptionKey(model);
    return {
        xml: serialiseXml(doc),
        id: root.getAttribute('id')?.trim() ?? '',
        version,
        title:
            firstChild(firstChild(doc.documentElement, 'head') ?? body, 'title')?.textContent?.trim() ?? '',
        languages: languagesOf(model),
        rootName: root.nodeName,
        layout,
        style,
        audit: readAudit(binds, root),
        recordAudio,
        encryptionKey,
        usesLocation,
        usesLastSaved: childElements(model, 'instance').some((i) =>
            i.getAttribute('src')?.trim().startsWith('jr://instance/last-saved'),
        ),
        mixedLists,
        triggers,
        ownTexts: ownTexts(doc),
        givesId,
    };
}
