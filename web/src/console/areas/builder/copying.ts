// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, TypedCell } from '@/converter/types';
import { type Clip, clipFromText, type ClipSheet, clipText } from './model/clipboard';

// Copied questions on their way through the browser's clipboard: as a table for spreadsheets, and whole, with their
// choices, for another form in this or another tab.

const KIND = 'application/x-obhijatra-questions';

/** What was copied last on this website, for when the browser does not hand over the clipboard. */
let held: { clip: Clip; text: string } | null = null;

const lines = (text: string): string => text.replaceAll('\r\n', '\n').trimEnd();

/** Answers the browser's own "copy" or "cut". */
export function giveClip(e: ClipboardEvent, clip: Clip): void {
    held = { clip, text: clipText(clip) };
    e.clipboardData?.setData('text/plain', held.text);
    e.clipboardData?.setData(KIND, JSON.stringify(clip));
    e.preventDefault();
}

/** Copies because of a button. */
export function copyClip(clip: Clip): void {
    let asked = false;
    const answer = (e: ClipboardEvent) => {
        asked = true;
        giveClip(e, clip);
        e.stopImmediatePropagation();
    };
    held = { clip, text: clipText(clip) };
    addEventListener('copy', answer, true);
    // The old way hands over both kinds, and works also where the website is not reached over https.
    document.execCommand('copy');
    removeEventListener('copy', answer, true);
    if (!asked) void navigator.clipboard?.writeText(held.text).catch(() => {});
}

const read = (text: string): Clip | null =>
    held && lines(text) === lines(held.text) ? held.clip : clipFromText(text);

/** The questions that somebody pastes with the keys or the browser's menu. */
export function clipIn(data: DataTransfer | null): Clip | null {
    return whole(data?.getData(KIND)) ?? read(data?.getData('text/plain') ?? '');
}

/** The questions in the clipboard, asked for by a button. "closed" when the browser does not tell. */
export async function clipNow(): Promise<Clip | null | 'closed'> {
    try {
        return read(await navigator.clipboard.readText());
    } catch {
        return held?.clip ?? 'closed';
    }
}

const isText = (x: unknown): x is string => typeof x === 'string';
const isTextOrNone = (x: unknown) => x === undefined || isText(x);
const KINDS: readonly unknown[] = ['text', 'number', 'boolean', 'date', 'error'] satisfies TypedCell['t'][];
/** A cell of converter/workbook-model.md, without a formula: a copy leaves it behind. */
function isCell(x: unknown): x is Cell {
    if (x === null || isText(x)) return true;
    if (typeof x !== 'object') return false;
    const { t, v, shown, n, fmt, f } = x as Partial<TypedCell>;
    const number = n === undefined || typeof n === 'number';
    return KINDS.includes(t) && isText(v) && isTextOrNone(shown) && number && isTextOrNone(fmt) && !f;
}

/** Another website can write anything under our name. */
function whole(text: string | undefined): Clip | null {
    if (!text) return null;
    const every = (all: unknown, is: (x: unknown) => boolean) => Array.isArray(all) && all.every(is);
    const isSheet = (x: unknown) => {
        const { headers, rows } = (x ?? {}) as Partial<ClipSheet>;
        return every(headers, isText) && every(rows, (cells) => every(cells, isCell));
    };
    try {
        const clip = JSON.parse(text) as Partial<Clip> | null;
        return [clip?.rows, clip?.choices, clip?.external].every(isSheet) ? (clip as Clip) : null;
    } catch {
        return null;
    }
}
