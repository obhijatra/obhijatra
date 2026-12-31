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
    /** Only when the answer of either entry can be meant: `example` leads to that of the one that is looked at, and
     * this to that of the one with the formula. */
    own?: string;
}

/** Functions that take the answers of all entries: [cost = max(${cost})] is the entry with the highest cost of all. */
const OF_ALL = /^(max|min|sum|count|count-non-empty|join)$/;

/**
 * Where a name in [ ] should lead. 'right': the way of the converter leads there. 'unknown': what is meant is not
 * known, or cannot be reached from there, so nothing is said.
 */
type Way = 'right' | 'unknown' | { text: string; own?: string };

/** What goes astray in a formula of this question, and the whole formula with every way right, as far as it is known. */
export function astrayIn(
    text: string,
    book: Workbook,
    question: Item | undefined,
    column: string,
): { parts: readonly Astray[]; right: string } {
    // Choices that come from the answers in a repeat are looked at from there.
    const isFromRepeat = column === 'choice_filter' && !!question?.list.startsWith('${');
    if (!text.includes('[') || !question || isFromRepeat) return { parts: [], right: text };
    const { names, parsed } = scan(text);
    const tree = parsed();
    if (!tree) return { parts: [], right: text };
    const own = placeOf(question, column);
    const next = stepsIn(book, names);
    const parts: Astray[] = [];
    let lost: { word: string; name: string; isKnown: boolean; both?: Pick<Astray, 'example' | 'own'> }[] = [];

    /** What a condition says of the entry in the words for it: names without ${…}, and position(). */
    const saidOf = (e: Expression, entry: Item): readonly (Item | 'position')[] => {
        switch (e.kind) {
            case 'constant':
                return [];
            case 'binary':
                return [...saidOf(e.left, entry), ...saidOf(e.right, entry)];
            case 'minus':
                return saidOf(e.of, entry);
            case 'brackets':
                return saidOf(e.inside, entry);
            case 'call':
                return e.name === 'position' ? ['position'] : e.args.flatMap((arg) => saidOf(arg, entry));
        }
        const item =
            e.head || e.steps[0] === '/' ? undefined : e.steps.reduce(next, entry as Item | undefined);
        return item && repeatsOf(item).includes(repeatsOf(entry)[0]!) ? [item] : [];
    };
    /** The way from an entry to `item`, which begins with `named`. */
    const wayTo = (named: Item, item: Item, entry: Item, said: readonly unknown[], isOfAll: boolean): Way => {
        const around = repeatsOf(own.parent);
        const isShared = (one: Item) => around.some((repeat) => isInside(one, repeat));
        if (!isShared(named) || !isShared(entry)) return 'right';
        /** By way of this group or repeat the converter goes. */
        let both = own.parent!;
        while (!isInside(named, both)) both = both.parent!;
        // While a new answer is looked at, the entries still have the one from before on a phone.
        if (column === 'constraint' && item === own) return 'unknown';
        const isFilter = column === 'choice_filter';
        const leadsToBoth = entry.depth === own.depth && isInside(entry, both);
        const fromOwn = `current()/${relativePath(pathOf(own), pathOf(named))}`;
        const repeat = repeatsOf(entry)[0]!;
        const isOwn = isInside(own, repeat);
        /** Those of which the answer in the same entry is meant. */
        const same = repeatsOf(item.parent).filter((one) => one === entry || isInside(entry, one));
        const isNearer =
            !(isOfAll && isInside(item, repeat)) &&
            repeatsOf(item.parent).filter((one) => isInside(own, one)).length > same.length;
        if (isNearer && isFilter) return 'right';
        // What stands before the [ ] is a single answer then, that of the entry with the formula.
        if (isOwn && !isNearer && entry.kind !== 'repeat') return isFilter ? 'right' : 'unknown';
        const its = repeatsOf(item)[0]!;
        const isIts = its === repeat || (isInside(repeat, its) && !isInside(own, its));
        if ((isIts || named === repeat) && isOfAll) {
            const all = around.find((one) => isInside(repeat, one))!;
            if (repeatsOf(both)[0] === all && (isFilter || leadsToBoth)) return 'right';
            const up = relativePath(pathOf(entry), pathOf(all));
            return { text: up + pathOf(named).slice(pathOf(all).length) };
        }
        const isWhole = named === item && item.kind === 'repeat' && (entry === item || isInside(entry, item));
        const way = isWhole ? allOf(item, entry) : relativePath(pathOf(entry), pathOf(named));
        // Its name with and without ${…} in one condition are the answers of two entries, if there are two.
        const isPart = repeatsOf(item).includes(repeat);
        const isSaid = isPart && (said.includes(item) || said.includes('position'));
        if (isSaid && !isOwn) return 'unknown';
        if (said.length && isOwn && isPart) {
            if (isFilter) return 'right';
            return isSaid && its === repeat ? { text: fromOwn } : { text: way, own: fromOwn };
        }
        if (isNearer) return { text: fromOwn };
        const isRight = isFilter
            ? same.every((one) => one !== entry && isInside(own, one))
            : leadsToBoth && !same.some((one) => isInside(one, both));
        return isRight ? 'right' : { text: way };
    };
    /** A condition in [ ], piece by piece: what one of them says does not tell what a name in another means. */
    const lookThrough = (e: Expression, entry: Item | undefined): Expression => {
        if (e.kind === 'binary' && /^(and|or)$/.test(e.operator))
            return { ...e, left: lookThrough(e.left, entry), right: lookThrough(e.right, entry) };
        if (e.kind === 'brackets') return { ...e, inside: lookThrough(e.inside, entry) };
        if (e.kind === 'call' && e.name === 'not')
            return { ...e, args: e.args.map((arg) => lookThrough(arg, entry)) };
        return look(e, entry, entry && saidOf(e, entry));
    };
    /** `entry`: behind what the [ ] stand; null outside of them, and undefined where that is not known. */
    const look = (
        e: Expression,
        entry: Item | null | undefined,
        said: readonly unknown[] = [],
        isOfAll = false,
    ): Expression => {
        const inner = (part: Expression) => look(part, entry, said);
        switch (e.kind) {
            case 'constant':
                return e;
            case 'binary':
                return { ...e, left: inner(e.left), right: inner(e.right) };
            case 'minus':
                return { ...e, of: inner(e.of) };
            case 'brackets':
                return { ...e, inside: inner(e.inside) };
            case 'call': {
                let around: Astray | undefined;
                const takesAll = OF_ALL.test(e.name) && (e.args.length === 1 || e.name === 'join');
                const args = e.args.map((arg, i) => {
                    // The converter writes these from the beginning of the form, or from each entry by itself.
                    const isRight =
                        e.name === 'indexed-repeat' ? i === 0 || i % 2 === 1 : e.name.endsWith('-if');
                    const known = parts.length;
                    const isPath = bare(arg).kind === 'path';
                    const to = look(arg, isRight ? undefined : entry, said, isPath && takesAll);
                    if (parts.length > known && isPath) around = parts.pop();
                    return to;
                });
                const call = { ...e, args };
                if (around) parts.push(around.own ? around : { ...around, example: asWritten(call, names) });
                return call;
            }
        }
        const word = e.steps[1] as string;
        const isNamed = !e.head && e.steps[0] === '/' && names.has(word);
        let item = e.head || isNamed ? undefined : entry === null ? own : entry;
        const steps = e.steps.map((step) => {
            item = next(item, step);
            return typeof step === 'string' ? step : lookThrough(step, e.head ? undefined : item);
        });
        if (isNamed && entry) {
            const named = next(undefined, word);
            const way = named && item ? wayTo(named, item, entry, said, isOfAll) : 'right';
            if (way === 'right') return { ...e, steps };
            const isKnown = way !== 'unknown';
            const from = (start: string): Expression => {
                // Behind "." no [ ] can be read.
                const text = start === '.' && typeof steps[2] === 'object' ? `../${named!.name}` : start;
                return { kind: 'path', head: { kind: 'constant', text }, steps: steps.slice(2) };
            };
            const both = isKnown && way.own && [way.text, way.own].map((to) => asWritten(from(to), names));
            lost.push({
                word,
                name: item!.name,
                isKnown,
                ...(both && { both: { example: both[0]!, own: both[1]! } }),
            });
            return isKnown ? from(way.text) : { ...e, steps };
        }
        const path = { ...e, steps };
        if (entry === null && lost.length) {
            const { name, word: first, both } = lost.find((one) => one.both) ?? lost[0]!;
            const all = [word, ...lost.map((one) => one.word)];
            if (lost.every((one) => one.isKnown))
                parts.push({ word: first, name, with: all, example: asWritten(path, names), ...both });
            lost = [];
        }
        return path;
    };
    const right = look(tree, null);
    return { parts, right: parts.length && !parts.some((part) => part.own) ? asWritten(right, names) : text };
}

/**
 * From where the converter goes: what is said about a row of a shared list stands beside the answers for it, and how
 * many times a repeat comes stands beside the repeat.
 */
export function placeOf(question: Item, column: string): Item {
    if (column === 'repeat_count') return { ...question, kind: 'question', name: `${question.name}_count` };
    if (!/^(create_if|update_if|entity_id|label)$/.test(column)) return question;
    const meta: Item = { ...question, kind: 'group', name: 'meta' };
    const entity: Item = { ...meta, name: 'entity', parent: meta, depth: question.depth + 1 };
    return { ...question, name: column, parent: entity, depth: question.depth + 2 };
}

/** The way to all entries of a repeat from inside one of them. */
export const allOf = (repeat: Item, from: Item): string =>
    `${relativePath(pathOf(from), pathOf(repeat.parent))}/${repeat.name}`;

const pathOf = (item: Item | null): string => (item ? `${pathOf(item.parent)}/${item.name}` : '/data');
