// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { DeviceError } from '../errors';

export interface EnrolmentLink {
    /** The server, for example https://survey.example.org. */
    url: string;
    code: string;
    /** Of the site's key; empty when the code was typed by hand and nobody has compared it yet. */
    fingerprint: string;
}

const codePattern = /^[0-9A-HJKMNP-TV-Z]{10}$/;

/**
 * Reads a code as people type it: small letters, hyphens and spaces do not matter, and the letters
 * that the alphabet leaves out count as the digits they look like. Null if it cannot be a code.
 */
export function readCode(typed: string): string | null {
    const code = typed
        .normalize('NFKC')
        .toUpperCase()
        .replace(/[\s\u2010-\u2015-]/g, '')
        .replace(/O/g, '0')
        .replace(/[IL]/g, '1');
    return codePattern.test(code) ? code : null;
}

/** Shows a code the way the administrator sees it: 7KQ2M-X4T9B. */
export const showCode = (code: string): string => `${code.slice(0, 5)}-${code.slice(5)}`;

/** Reads the link of an enrolment QR code: https://<server>/collect/#e=<code>.<fingerprint> */
export function readLink(link: string): EnrolmentLink {
    let u: URL;
    try {
        u = new URL(link.trim());
    } catch {
        throw new DeviceError('bad_link');
    }
    const [, code, fingerprint] = /^#e=([^.]+)\.([A-Za-z0-9_-]{43})$/.exec(u.hash) ?? [];
    const read = code === undefined ? null : readCode(code);
    if (!read || fingerprint === undefined || !isSafe(u)) throw new DeviceError('bad_link');
    return { url: u.origin, code: read, fingerprint };
}

/** Reads a server's address and a code typed by hand. */
export function readTyped(server: string, typed: string): EnrolmentLink {
    const code = readCode(typed);
    if (!code) throw new DeviceError('bad_code');
    const address = /^https?:\/\//i.test(server.trim()) ? server.trim() : `https://${server.trim()}`;
    const url = safeOrigin(address);
    if (!url) throw new DeviceError('bad_link');
    return { url, code, fingerprint: '' };
}

/**
 * The address under which this page was opened, as somebody would type it. This computer is called
 * localhost here, because an address without HTTPS is accepted under no other name.
 */
export function ownAddress({ protocol, host, hostname, port }: Location | URL): string {
    if (protocol === 'https:') return host;
    const here = /^(127\.\d+\.\d+\.\d+|\[::1\])$/.test(hostname);
    return `${protocol}//${here ? `localhost${port && `:${port}`}` : host}`;
}

/** Scheme, host and port of an address that may be used for a server. Null if it may not. */
export function safeOrigin(address: string): string | null {
    try {
        const u = new URL(address);
        return isSafe(u) ? u.origin : null;
    } catch {
        return null;
    }
}

/** Only HTTPS, except to this same computer, which has one name here as on the server. */
function isSafe(u: URL): boolean {
    return u.protocol === 'https:' || (u.protocol === 'http:' && u.hostname === 'localhost');
}

/** The part of a fingerprint that a person compares with the administrator's screen. */
export const shortFingerprint = (fingerprint: string): string => fingerprint.slice(0, 12);
