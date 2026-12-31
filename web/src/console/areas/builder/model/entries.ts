// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { type Expression, mapExpression, relativePath, writeExpression } from '@/engine/xpath';
import { isInside, type Item, outlineOf } from './outline';
import { bare, scan } from './scan';

// Names in [ ] when the formula stands in a repeat itself. There a way starts at each entry that is looked at. But
// the converter writes ${name} as everywhere: when a repeat holds both, as the way from the question with the
// formula. For a question in "member", count(${illness}[${cost} > 5]) becomes count(../illness[../illness/cost > 5]).
// From an illness that is the cost of every illness of this member, at which phones stop, and from a question or for
// a formula in a group it mostly leads to nothing.

/** The repeats in which something is asked, the nearest first. A repeat is one of its own. */
export function repeatsOf(item: Item | null | undefined): readonly Item[] {
    const all: Item[] = [];
    for (let up = item; up; up = up.parent) if (up.kind === 'repeat') all.push(up);
    return all;
}

/** Where a step of a path leads from an item. The names are those of scan(). */
export function stepsIn(book: Workbook, names: ReadonlyMap<string, string>) {
    const { byName } = outlineOf(book);
    return (from: Item | undefined, step: string | Expression): Item | undefined => {
        if (typeof step !== 'string' || /^[./]$/.test(step)) return from;
        if (step === '..') return from?.parent ?? undefined;
        const items = byName.get(names.get(step) ?? step)?.filter((item) => !item.disabled);
        return items?.length === 1 ? items[0] : undefined;
    };
}

/** With the names in ${…} again. */
export const asWritten = (e: Expression, names: ReadonlyMap<string, string>): string =>
    writeExpression(
        mapExpression(e, (part) => {
            if (part.kind !== 'path') return part;
            const isName = (i: number) => part.steps[i - 1] === '/' && names.has(part.steps[i] as string);
            const steps = part.steps
                .map((step, i) => (isName(i) ? `\${${names.get(step as string)}}` : step))
                .filter((_, i) => !isName(i + 1));
            return { ...part, steps };
        }),
    );

/** A name in [ ] that leads to the wrong answers. */
export interface Astray {
    /** The words of the references, see scan(): of the name, of the others that go astray there, of the whole path. */
    word: string;
    with: readonly string[];
    name: string;
    /** The function or the path in which it stands, with every way right. */
    example: string;
}

/** Functions that take the answers of all entries: [cost = max(${cost})] is the entry with the highest cost of all. */
const OF_ALL = /^(max|min|sum|count|count-non-empty|join)$/;
const COMPARES = /^(=|!=|<|<=|>|>=)$/;

/** Whose answer a name in [ ] means: that of the entry that is looked at, of the one with the formula, or of all. */
type Whose = 'its' | 'own' | 'all';

/** What goes astray in a formula of this question, and the whole formula with every way right. */
export function astrayIn(
    text: string,
    book: Workbook,
    question: Item | undefined,
    column: string,
): { parts: readonly Astray[]; right: string } {
    const { names, parsed } = scan(text);
    const tree = text.includes('[') ? parsed() : null;
    // Choices that come from the answers in a repeat are looked at from there.
    const isFromRepeat = column === 'choice_filter' && !!question?.list.startsWith('${');
    if (!tree || !question || isFromRepeat) return { parts: [], right: text };
    const own = placeOf(question, column);
    const next = stepsIn(book, names);
    const isShared = (item: Item) => repeatsOf(own.parent).some((repeat) => isInside(item, repeat));
    const parts: Astray[] = [];
    let lost: { word: string; name: string }[] = [];

    /** Whether a side of a comparison says something of the entry in the words for it: a name without ${…}, or its number. */
    const saysIts = (e: Expression): boolean => {
        switch (e.kind) {
            case 'constant':
                return false;
            case 'binary':
                return saysIts(e.left) || saysIts(e.right);
            case 'minus':
                return saysIts(e.of);
            case 'brackets':
                return saysIts(e.inside);
            case 'call':
                return (e.name === 'position' && !e.args.length) || e.args.some(saysIts);
        }
        return !e.head && e.steps[0] !== '/' && e.steps[0] !== '..';
    };
    /** The way from an entry to `item`, which begins with `named`; null when the one of the converter leads there. */
    const wayTo = (named: Item, item: Item, entry: Item, whose: Whose): string | null => {
        if (!isShared(named) || !isShared(entry)) return null;
        const starts = (both: Item) => entry.depth === own.depth && isInside(entry, both);
        const inBoth = () => {
            let both = own.parent!;
            while (!isInside(named, both)) both = both.parent!;
            return both;
        };
        const repeat = repeatsOf(entry)[0]!;
        const isItsOwn = item.kind !== 'repeat' && repeatsOf(item)[0] === repeat;
        if (whose === 'all' && isItsOwn) {
            if (!isInside(own, repeat) && (column === 'choice_filter' || starts(inBoth()))) return null;
            return allOf(repeat, entry) + pathOf(named).slice(pathOf(repeat).length);
        }
        // Its name and ${…} in one comparison are answers of two entries. Only the one with the formula can be the other.
        if (whose === 'own' && isItsOwn) {
            if (column === 'choice_filter' || !isInside(own, repeat)) return null;
            return `current()/${relativePath(pathOf(own), pathOf(named))}`;
        }
        /** Those of which the answer in the same entry is meant. */
        const same = repeatsOf(item.parent).filter((one) => one === entry || isInside(entry, one));
        if (column === 'choice_filter') {
            // There it begins with current(), which is the question in every place.
            if (same.every((one) => one !== entry && isInside(own, one))) return null;
        } else {
            const both = inBoth();
            if (starts(both) && !same.some((one) => isInside(one, both))) return null;
        }
        const isWithin = whose === 'all' && isInside(item, repeat);
        const isNearer =
            !isWithin && repeatsOf(item.parent).filter((one) => isInside(own, one)).length > same.length;
        const from = isNearer ? own : entry;
        const isWhole = named === item && item.kind === 'repeat' && (from === item || isInside(from, item));
        const way = isWhole ? allOf(item, from) : relativePath(pathOf(from), pathOf(named));
        return isNearer ? `current()/${way}` : way;
    };
    /** `entry`: behind what the [ ] stand; null outside of them, and undefined where that is not known. */
    const look = (e: Expression, entry: Item | null | undefined, whose: Whose = 'its'): Expression => {
        const inner = (part: Expression) => look(part, entry, whose);
        switch (e.kind) {
            case 'constant':
                return e;
            case 'binary': {
                if (!entry || !COMPARES.test(e.operator))
                    return { ...e, left: inner(e.left), right: inner(e.right) };
                const beside = (other: Expression): Whose => (saysIts(other) ? 'own' : 'its');
                const left = look(e.left, entry, beside(e.right));
                return { ...e, left, right: look(e.right, entry, beside(e.left)) };
            }
            case 'minus':
                return { ...e, of: inner(e.of) };
            case 'brackets':
                return { ...e, inside: inner(e.inside) };
            case 'call': {
                let around: Astray | undefined;
                const args = e.args.map((arg, i) => {
                    // The converter writes these from the beginning of the form, or from each entry by itself.
                    const isRight =
                        e.name === 'indexed-repeat' ? i === 0 || i % 2 === 1 : e.name.endsWith('-if');
                    const known = parts.length;
                    const isPath = bare(arg).kind === 'path';
                    const isOfAll = OF_ALL.test(e.name) && (e.args.length === 1 || e.name === 'join');
                    const of = isPath && isOfAll ? 'all' : whose;
                    const to = look(arg, isRight ? undefined : entry, of);
                    if (parts.length > known && isPath) around = parts.pop();
                    return to;
                });
                const call = { ...e, args };
                if (around) parts.push({ ...around, example: asWritten(call, names) });
                return call;
            }
        }
        const word = e.steps[1] as string;
        const isNamed = !e.head && e.steps[0] === '/' && names.has(word);
        let item = e.head || isNamed ? undefined : entry === null ? own : entry;
        const steps = e.steps.map((step) => {
            item = next(item, step);
            return typeof step === 'string' ? step : look(step, e.head ? undefined : item);
        });
        if (isNamed && entry) {
            const named = next(undefined, word);
            let way = named && item && wayTo(named, item, entry, whose);
            if (!way) return { ...e, steps };
            // Behind "." no [ ] can be read.
            if (way === '.' && typeof steps[2] === 'object') way = `../${named!.name}`;
            lost.push({ word, name: item!.name });
            return { kind: 'path', head: { kind: 'constant', text: way }, steps: steps.slice(2) };
        }
        const path = { ...e, steps };
        if (entry === null && lost.length) {
            parts.push({
                ...lost[0]!,
                with: [word, ...lost.map((one) => one.word)],
                example: asWritten(path, names),
            });
            lost = [];
        }
        return path;
    };
    const right = look(tree, null);
    return { parts, right: parts.length ? asWritten(right, names) : text };
}

/** From where the converter goes: what is said about a row of a shared list stands beside the answers for it. */
export function placeOf(question: Item, column: string): Item {
    if (!/^(create_if|update_if|entity_id|label)$/.test(column)) return question;
    const meta: Item = { ...question, kind: 'group', name: 'meta' };
    return { ...question, name: 'entity', parent: meta, depth: question.depth + 1 };
}

/** The way to all entries of a repeat from inside one of them. */
export const allOf = (repeat: Item, from: Item): string =>
    `${relativePath(pathOf(from), pathOf(repeat.parent))}/${repeat.name}`;

const pathOf = (item: Item | null): string => (item ? `${pathOf(item.parent)}/${item.name}` : '/data');
