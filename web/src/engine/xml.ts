// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { composed } from '@/lib/search';
import { FormError, type FormErrorCode } from './errors';

export const XFORMS = 'http://www.w3.org/2002/xforms';
export const JAVAROSA = 'http://openrosa.org/javarosa';
export const OPENROSA = 'http://openrosa.org/xforms';
export const ODK = 'http://www.opendatakit.org/xforms';

/** The same limits as the server applies when a form is published (contracts/xform-profile.md). */
const MAX_CHARACTERS = 20 * 1024 * 1024;
const MAX_DEPTH = 100;

interface Refusals {
    readonly malformed: FormErrorCode;
}

function depthOf(root: Element): number {
    let depth = 1;
    let deepest = 1;
    let at: Element | null = root;
    while (at) {
        if (at.firstElementChild) {
            at = at.firstElementChild;
            depth++;
            if (depth > deepest) deepest = depth;
            continue;
        }
        while (at && at !== root && !at.nextElementSibling) {
            at = at.parentElement;
            depth--;
        }
        at = !at || at === root ? null : at.nextElementSibling;
    }
    return deepest;
}

/** Reads XML from outside: no document types, no more than 20 MB, no deeper than 100 levels. */
export function parseXml(text: string, refuse: Refusals = { malformed: 'form_not_xml' }): Document {
    if (text.length > MAX_CHARACTERS) throw new FormError('form_too_large');
    if (/<!(?:DOCTYPE|ENTITY)/i.test(text)) throw new FormError('form_has_doctype');
    const doc = new DOMParser().parseFromString(text.trimStart(), 'application/xml');
    if (doc.getElementsByTagNameNS('*', 'parsererror').length > 0) throw new FormError(refuse.malformed);
    if (depthOf(doc.documentElement) > MAX_DEPTH) throw new FormError('form_too_deep');
    return doc;
}

export function serialiseXml(doc: Document): string {
    return new XMLSerializer().serializeToString(doc);
}

export function childElements(parent: Element, name?: string): Element[] {
    const all = Array.from(parent.children);
    return name === undefined ? all : all.filter((e) => e.localName === name);
}

export function firstChild(parent: Element, name: string): Element | null {
    return childElements(parent, name)[0] ?? null;
}

/** What a record says about itself, whatever prefix its `meta` has. */
export function metaIn(xml: string, name: 'instanceID' | 'deprecatedID' | 'instanceName'): string | null {
    const meta = firstChild(parseXml(xml, { malformed: 'record_not_xml' }).documentElement, 'meta');
    return (meta && firstChild(meta, name)?.textContent?.trim()) || null;
}

/** The record with another ID, where it has a place for one. */
export function withInstanceId(xml: string, id: string): string {
    const doc = parseXml(xml, { malformed: 'record_not_xml' });
    const meta = firstChild(doc.documentElement, 'meta');
    const own = meta && firstChild(meta, 'instanceID');
    if (own) own.textContent = id;
    return serialiseXml(doc);
}

const ESCAPES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;' };
// XML 1.0 has no way to write these, so a record holding one could never be read again.
// oxlint-disable-next-line no-control-regex
const NOT_XML = /[\u0000-\u0008\u000B\u000C\u000E-\u001F\uFFFE\uFFFF]/g;

export function escapeText(text: string): string {
    return text.replace(/[&<>]/g, (c) => ESCAPES[c] as string);
}

/** Text as it is stored: composed, without characters XML cannot hold and without halves of a pair. */
export function cleanText(text: string): string {
    return composed(text.replace(NOT_XML, '').replace(/\p{Surrogate}/gu, ''));
}
