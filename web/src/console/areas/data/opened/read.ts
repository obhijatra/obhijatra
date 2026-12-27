// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { childElements, JAVAROSA, parseXml } from '@/engine/xml';
import type { Flag } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';
import type { Data } from '../answers';
import { isNumber } from '../numeral';
import type { Shape } from '../shape';

// Reads an opened record into the same shape as the server stores the others in (package xform in
// server/, read.go and values.go), so that every page can show both without knowing which it is.

export interface OpenRecord {
    data: Data;
    instance: string;
    title: string;
    flags: Flag[];
}

export function readRecord(xml: string, shape: Shape, version: string): OpenRecord {
    const root = parseXml(xml, { malformed: 'record_not_xml' }).documentElement;
    const out: OpenRecord = { data: {}, instance: '', title: '', flags: [] };
    const flag = (path: string, code: string) => {
        if (!out.flags.some((f) => f.path === path && f.code === code)) out.flags.push({ path, code });
    };

    function group(element: Element, path: string): Record<string, unknown> {
        const data: Record<string, unknown> = {};
        const seen = new Set<string>();
        for (const child of childElements(element)) {
            if (child.hasAttributeNS(JAVAROSA, 'template')) continue;
            const at = path ? `${path}/${child.localName}` : child.localName;
            const field = shape.fieldIn(version, at);
            const name = (field?.path ?? at).split('/').at(-1)!;
            if (at === 'meta/instanceID') out.instance = child.textContent.trim();
            if (at === 'meta/instanceName') out.title = child.textContent.trim();
            // Every record has this block, whatever the form says.
            const kind = field?.kind ?? (at === 'meta' ? 'group' : null);
            if (!kind) {
                if (path !== 'meta') flag(at, 'unknown');
                continue;
            }
            if (seen.has(name) && kind !== 'repeat') {
                flag(at, 'unknown');
                continue;
            }
            seen.add(name);
            if (kind === 'repeat') {
                ((data[name] ??= []) as unknown[]).push(group(child, at));
            } else if (kind === 'group') {
                const inner = group(child, at);
                if (Object.keys(inner).length) data[name] = inner;
            } else {
                const text = child.textContent;
                if (!text.trim()) continue;
                const value = toValue(field!.type ?? '', text);
                if (value === null) flag(field!.path, 'type');
                const known = field!.choices_from || !field!.choices?.length ? null : field!.choices;
                const chosen = Array.isArray(value) ? value : [value ?? text];
                if (known && !chosen.every((v) => known.some((c) => c.value === v)))
                    flag(field!.path, 'choice');
                data[name] = value ?? composed(text);
            }
        }
        return data;
    }
    out.data = group(root, '');
    return out;
}

const WHOLE = /^[+-]?\d+$/;
const DATE = /^\d{4}-\d{2}-\d{2}(Z|[+-]\d{2}:\d{2})?$/;
const TIME = /^([01]\d|2[0-3]):[0-5]\d(:[0-5]\d(\.\d+)?)?(Z|[+-]\d{2}(:?\d{2})?)?$/;

/** An answer as it is stored, or null when it does not fit its kind and stays the text it is. */
export function toValue(type: string, text: string): unknown {
    const t = text.trim();
    switch (type) {
        case 'int':
            return WHOLE.test(t) && Number.isSafeInteger(Number(t)) ? Number(t) : null;
        case 'decimal':
            return isNumber(t) ? t : null;
        case 'boolean':
            return /^(true|false|1|0)$/.test(t) ? t : null;
        case 'date':
            return isDay(t) ? t : null;
        case 'time':
            return TIME.test(t) ? t : null;
        case 'dateTime':
            return t[10] === 'T' && isDay(t.slice(0, 10)) && TIME.test(t.slice(11)) ? t : null;
        case 'geopoint':
            return point(t);
        case 'geotrace':
            return points(t, 2);
        case 'geoshape':
            return points(t, 3);
        case 'select':
        case 'rank':
            return t.split(/\s+/);
        case 'select1':
        case 'binary':
        case 'barcode':
            return t;
    }
    // Spaces around a typed answer are part of it. The same letter can be typed in two ways that look alike.
    return composed(text);
}

function isDay(t: string): boolean {
    if (!DATE.test(t)) return false;
    const day = t.slice(0, 10);
    const at = new Date(`${day}T00:00:00Z`);
    return !Number.isNaN(at.getTime()) && at.toISOString().startsWith(day);
}

/** Latitude, longitude, altitude, accuracy; the last two may be missing. */
function point(t: string) {
    const parts = t.trim().split(/\s+/);
    if (parts.length < 2 || parts.length > 4 || !parts.every((p) => isNumber(p) && p.length <= 40))
        return null;
    const [lat, lon, alt, acc] = parts.map(Number) as [number, number, number?, number?];
    if (Math.abs(lat) > 90 || Math.abs(lon) > 180) return null;
    return { lat, lon, ...(alt !== undefined && { alt }), ...(acc !== undefined && { acc }) };
}

function points(t: string, least: number) {
    const all = t
        .replace(/[;\s]+$/, '')
        .split(';')
        .map(point);
    return all.length >= least && !all.includes(null) ? all : null;
}
