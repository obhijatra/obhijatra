// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Jwk, publicJwk } from '../crypto/jws';
import { isObject } from '../crypto/json';
import type { Digest } from '../crypto/sealing';

// The messages of contracts/osp-v1.md that a device receives. Everything is checked before use, even
// when it is signed: a fault on the server must not break the store on the device.

export interface Hello {
    osp: number[];
    site: string;
    name: string;
    /** Of every key the server still signs with: more than one while it changes its key. */
    fingerprints: string[];
    time: number;
    nonce: string;
}

export interface SiteDescriptor {
    id: string;
    name: string;
    /** The address that the administrator has set; "" if none. */
    url: string;
    jwk: Jwk;
    /** The signing key that will take the place of jwk. */
    next_jwk?: Jwk;
    /** Public sealing keys of the server. */
    seal: string[];
    iat: number;
}

export interface Policy {
    pin_min: number;
    lock_after_s: number;
    /** 0 means no limit. */
    max_offline_days: number;
    media_network: 'any' | 'wifi';
    max_file_bytes: number;
    /** "" means that any version may begin new records. */
    min_app: string;
}

export interface SiteItem {
    name: string;
    languages: string[];
    policy: Policy;
    descriptor: string;
}

export interface AccountItem {
    id: string;
    name: string;
    capabilities: string[];
    properties: Record<string, string>;
}

export interface ProjectItem {
    name: string;
    description: string;
    colour: string;
    /** What the person may do in this project. */
    capabilities?: string[];
}

export interface FormAttachment {
    name: string;
    /** A file to download … */
    sha256?: string;
    size?: number;
    type?: string;
    /** … or a list whose rows are on this device. */
    list?: string;
}

export interface FormItem {
    project: string;
    xml_form_id: string;
    name: string;
    titles: Record<string, string>;
    version_id: string;
    version: string;
    state: 'open' | 'closing';
    xform: Digest;
    attachments: FormAttachment[];
    /** recipients count only for "e2ee"; a "sealed" form uses the site's own keys. */
    encryption: { mode: string; recipients?: string[] };
    settings: { auto_send: boolean; keep_sent_days: number; allow_edit_sent: boolean };
}

export interface ListItem {
    project: string;
    name: string;
    title: string;
    properties: string[];
}

export interface SubmissionItem {
    instance: string;
    form: string;
    state: string;
    note: string;
    /** How many revisions the server has, from 1. */
    revision: number;
    may_edit: boolean;
    /** "waiting" while a change of a shared list in it has not been dealt with; otherwise "done". */
    lists?: string;
}

export interface MessageItem {
    title: string;
    body: string;
    from: string;
    at: number;
}

export interface CommandItem {
    type: string;
    /** For "resend": only records finished after this time, in milliseconds; 0 for all. */
    since?: number;
    /** For "wipe": "drop" also deletes finished records that have not been sent. */
    records?: string;
}

export interface PageItem {
    kind: string;
    id: string;
    op: 'put' | 'delete';
    data: Record<string, unknown>;
}

export interface Page {
    site: string;
    device: string;
    reset: boolean;
    more: boolean;
    cursor: string;
    /** The server's clock when it made the page. */
    time: number;
    items: PageItem[];
}

export interface Receipt {
    /** The device whose request was answered. */
    device: string;
    package: string;
    manifest: string;
    status: 'accepted' | 'duplicate' | 'quarantined' | 'rejected';
    reason: string;
    /** The server's clock when it was signed. */
    at: number;
}

export interface Missing {
    sha256: string;
    have: number;
}

export interface PackageResult {
    package: string;
    state: string;
    receipt: string;
    /** Why the server could not deal with it now; only when it "failed". */
    code: string;
    missing: Missing[];
}

const isText = (v: unknown): v is string => typeof v === 'string';
const isSize = (v: unknown): v is number => Number.isSafeInteger(v) && (v as number) >= 0;
const isHash = (v: unknown): v is string => isText(v) && /^[0-9a-f]{64}$/.test(v);
/** A key that records can be sealed to (contracts/crypto-v1.md, section 2). */
const isRecipient = (v: string) => v.startsWith('age1pq1');
const texts = (v: unknown): v is string[] => Array.isArray(v) && v.every(isText);

export function readHello(v: unknown): Hello | null {
    if (!isObject(v) || !Array.isArray(v.osp) || !isText(v.site) || !texts(v.fingerprints)) return null;
    return isText(v.name) && isText(v.nonce) && isSize(v.time) ? (v as unknown as Hello) : null;
}

export function readDescriptor(v: Record<string, unknown>): SiteDescriptor | null {
    const jwk = publicJwk(v.jwk);
    if (v.v !== 1 || !jwk || !isText(v.id) || !v.id || !isText(v.name)) return null;
    if (!texts(v.seal) || v.seal.length === 0 || !v.seal.every(isRecipient) || !isSize(v.iat)) return null;
    const next = publicJwk(v.next_jwk);
    const { id, name, seal, iat } = v as unknown as SiteDescriptor;
    const url = isText(v.url) ? v.url : '';
    return { id, name, url, jwk, seal, iat, ...(next && { next_jwk: next }) };
}

/** What counts where the administrator has set nothing. */
export const defaultPolicy: Policy = {
    pin_min: 6,
    lock_after_s: 900,
    max_offline_days: 0,
    media_network: 'any',
    // Sealed, a file of this size still fits the fixed limit of 500 MiB.
    max_file_bytes: 499 << 20,
    min_app: '',
};

/**
 * Reads the administrator's rules. A number that is missing or 0 sets no limit, and one that would
 * make the app unusable or unsafe is taken as the nearest that does not.
 */
export function readPolicy(v: unknown): Policy {
    const p = isObject(v) ? v : {};
    const within = (name: 'pin_min' | 'lock_after_s' | 'max_file_bytes', least: number, most: number) => {
        const n = p[name];
        return isSize(n) && n > 0 ? Math.min(most, Math.max(least, n)) : defaultPolicy[name];
    };
    return {
        pin_min: within('pin_min', 4, 64),
        lock_after_s: within('lock_after_s', 30, 86_400),
        max_offline_days: isSize(p.max_offline_days) ? p.max_offline_days : 0,
        media_network: p.media_network === 'wifi' ? 'wifi' : 'any',
        max_file_bytes: within('max_file_bytes', 1, defaultPolicy.max_file_bytes),
        min_app: isText(p.min_app) ? p.min_app : '',
    };
}

/** The keys that the server names for a form; what is not a key is passed over. */
export const recipientsOf = ({ mode, recipients }: FormItem['encryption']): string[] =>
    mode === 'e2ee' && Array.isArray(recipients) ? recipients.filter((r) => isText(r) && isRecipient(r)) : [];

export function readPage(v: Record<string, unknown>): Page | null {
    const { site, device, cursor, time, items } = v;
    if (v.v !== 1 || !isText(site) || !isText(device) || !isText(cursor) || !isSize(time)) return null;
    if (!Array.isArray(items)) return null;
    const read = items.map(readItem);
    if (read.includes(null)) return null;
    return {
        site,
        device,
        cursor,
        time,
        reset: v.reset === true,
        more: v.more === true,
        items: read as PageItem[],
    };
}

function readItem(v: unknown): PageItem | null {
    if (!isObject(v) || !isText(v.kind) || !isText(v.id) || !v.id) return null;
    if (v.op === 'delete') return { kind: v.kind, id: v.id, op: 'delete', data: {} };
    if (v.op !== 'put' || !isObject(v.data) || !fits(v.kind, v.data)) return null;
    return { kind: v.kind, id: v.id, op: 'put', data: v.data };
}

/** Checks the fields that this code relies on. Kinds that a later version adds are let through. */
function fits(kind: string, d: Record<string, unknown>): boolean {
    switch (kind) {
        case 'site':
            return isText(d.descriptor) && isObject(d.policy);
        case 'form':
            return isForm(d);
        case 'list':
            return isText(d.name) && texts(d.properties);
        case 'entity':
            return (
                [d.list, d.uuid].every((id) => isText(id) && id !== '') &&
                isText(d.label) &&
                isSize(d.version) &&
                isObject(d.data)
            );
        case 'command':
            return isText(d.type) && (d.since === undefined || isSize(d.since));
        case 'submission':
            return isText(d.instance) && isText(d.state) && isText(d.note);
        default:
            return true;
    }
}

function isForm(d: Record<string, unknown>): boolean {
    const { xform, attachments, encryption, settings } = d;
    if (!isText(d.version_id) || !d.version_id || !isText(d.name) || !isText(d.state)) return false;
    if (![d.project, d.xml_form_id, d.version].every(isText)) return false;
    if (!isObject(xform) || !isHash(xform.sha256) || !isSize(xform.size)) return false;
    if (!isObject(encryption) || !isText(encryption.mode)) return false;
    if (!isObject(settings) || !isSize(settings.keep_sent_days)) return false;
    return Array.isArray(attachments) && attachments.every(isAttachment);
}

function isAttachment(v: unknown): boolean {
    if (!isObject(v) || !isText(v.name)) return false;
    return isText(v.list) || (isHash(v.sha256) && isSize(v.size));
}

export function readResults(v: Record<string, unknown>): PackageResult[] | null {
    if (!Array.isArray(v.results)) return null;
    return v.results.map((r: unknown) => {
        const o = isObject(r) ? r : {};
        const missing = (Array.isArray(o.missing) ? o.missing : []).filter(
            (m: unknown): m is Missing => isObject(m) && isHash(m.sha256) && isSize(m.have),
        );
        return {
            package: isText(o.package) ? o.package : '',
            state: isText(o.state) ? o.state : '',
            receipt: isText(o.receipt) ? o.receipt : '',
            code: isText(o.code) ? o.code : '',
            missing,
        };
    });
}

const statuses = ['accepted', 'duplicate', 'quarantined', 'rejected'];

export function readReceipt(v: Record<string, unknown>, site: string): Receipt | null {
    if (v.v !== 1 || v.site !== site || !isText(v.device)) return null;
    if (!isText(v.package) || !isHash(v.manifest)) return null;
    if (!isText(v.status) || !statuses.includes(v.status) || !isSize(v.at)) return null;
    return {
        device: v.device,
        package: v.package,
        manifest: v.manifest,
        status: v.status as Receipt['status'],
        reason: isText(v.reason) ? v.reason : '',
        at: v.at,
    };
}

/** What the server says after it has taken in a device's keys. */
export interface Enrolled {
    device: string;
    account: { id: string; name: string };
}

/** Reads the answer to an enrolment; own says what it must repeat. Null if it is not for this device. */
export function readEnrolled(
    v: Record<string, unknown>,
    own: { site: string; j: string; request_kid: string; record_kid: string },
): Enrolled | null {
    if (v.v !== 1 || Object.entries(own).some(([name, value]) => v[name] !== value)) return null;
    const { device, account } = v;
    if (!isText(device) || !device || !isObject(account) || !isText(account.id) || !account.id) return null;
    return isText(account.name) ? { device, account: { id: account.id, name: account.name } } : null;
}
