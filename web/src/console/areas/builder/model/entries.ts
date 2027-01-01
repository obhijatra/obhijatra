// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { type Expression, mapExpression, relativePath, writeExpression } from '@/engine/xpath';
import { savedIn, writtenOf } from './entities';
import { isInside, type Item, outlineOf } from './outline';
import { bare, scan } from './scan';
import { sheetOf, valueOf } from './sheets';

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

/** The repeat of which this question keeps the number of the entry, with position(..). */
export function numberedIn(book: Workbook, item: Item): Item | null {
    const sheet = sheetOf(book, 'survey')!;
    const isKept = /^position\(\s*\.\.\s*\)$/.test(valueOf(sheet, sheet.rows[item.row], 'calculation'));
    return isKept ? item.parent : null;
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

/** A name that leads to the wrong answers, mostly one in [ ]. */
export interface Astray {
    /** The words of the references, see scan(): of the name, of the others that go astray there, of the whole path. */
    word: string;
    with: readonly string[];
    name: string;
    /** The function or the path in which it stands, with every way right. Empty when that is not known. */
    example: string;
    /** Only when the answer of either entry can be meant: `example` leads to that of the one that is looked at, and
     * this to that of the one with the formula. */
    own?: string;
    /** Only when the name stands in front of the [ ], and they compare its one answer with itself: how to find the
     * entries with the same answer, which shows with what the path has to begin. */
    entries?: string;
}

type Path = Extract<Expression, { kind: 'path' }>;

const pathTo = (text: string): Path => ({ kind: 'path', head: null, steps: text.split(/(\/)/) });

/** Functions that look for one value in another. */
const LOOKS_FOR = /^(selected|is-selected|contains|starts-with|ends-with)$/;

/** Functions that take the answers of all entries: [cost = max(${cost})] is the entry with the highest cost of all. */
const OF_ALL = /^(max|min|sum|count|count-non-empty|join)$/;

/**
 * Where a name in [ ] should lead. 'right': the way of the converter leads there. 'unknown': what is meant is not
 * known, or cannot be reached from there, so nothing is said. `isMinor`: not a reason to speak of it, but part of the
 * advice when something else goes astray.
 */
type Way = 'right' | 'unknown' | { text: string; own?: string; isMinor?: boolean };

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
    const { names: known, parsed } = scan(text);
    const tree = parsed();
    if (!tree) return { parts: [], right: text };
    const names = new Map(known);
    const own = placeOf(question, column, book);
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
                return e.name === 'position' && !e.args.length
                    ? ['position']
                    : e.args.flatMap((arg) => saidOf(arg, entry));
        }
        if (e.head || e.steps[0] === '/') return [];
        let item: Item | undefined = entry;
        for (const step of e.steps) {
            item = next(item, step);
            if (!item || !repeatsOf(item).includes(repeatsOf(entry)[0]!)) return [];
        }
        return [item];
    };
    /**
     * The answers that stand there as ${name} and can be those of the entry: each by itself, or all of a repeat
     * within it. For `isOfAll` see OF_ALL: in the same repeat that is every entry, and not this one.
     */
    const namedOf = (e: Expression, entry: Item, isOfAll = false): readonly Item[] => {
        const inner = (part: Expression) => namedOf(part, entry, isOfAll);
        switch (e.kind) {
            case 'constant':
                return [];
            case 'binary':
                return [...inner(e.left), ...inner(e.right)];
            case 'minus':
                return inner(e.of);
            case 'brackets':
                return inner(e.inside);
            case 'call': {
                // indexed-repeat(what, repeat, number, …) says itself of which entry the answer is.
                const isLooked = (i: number) => e.name !== 'indexed-repeat' || (i > 0 && i % 2 === 0);
                const isAll = isOfAll || (OF_ALL.test(e.name) && e.args.length === 1);
                return e.args.flatMap((arg, i) => (isLooked(i) ? namedOf(arg, entry, isAll) : []));
            }
        }
        if (e.head || e.steps[0] !== '/') return [];
        const item = e.steps.reduce(next, undefined as Item | undefined);
        const repeat = repeatsOf(entry)[0]!;
        if (!item || !isInside(item, repeat)) return [];
        const its = repeatsOf(item)[0]!;
        const isEntrys = its === repeat ? !isOfAll : isOfAll || !isInside(own, its);
        return isEntrys ? [item] : [];
    };
    /** The converter writes the way to this one from the beginning of the form. */
    const isFromTop = (named: Item) => !repeatsOf(own.parent).some((one) => isInside(named, one));
    /**
     * The questions of which a condition behind `entry` asks the answer: that of the entry that is looked at, or with
     * `isOwn` that of the one with the formula. For the number of an entry it is the repeat.
     */
    const askedIn = (e: Expression, entry: Item, isOwn: boolean): readonly (Item | null | undefined)[] => {
        const inner = (part: Expression) => askedIn(part, entry, isOwn);
        switch (e.kind) {
            case 'constant':
                return [];
            case 'binary':
                return [...inner(e.left), ...inner(e.right)];
            case 'minus':
                return inner(e.of);
            case 'brackets':
                return inner(e.inside);
            case 'call': {
                if (e.name !== 'position') return e.args.flatMap(inner);
                const [of] = e.args;
                if (isOwn || (of && of.kind !== 'path')) return [];
                return [of ? of.steps.reduce(next, entry as Item | undefined) : repeatsOf(entry)[0]];
            }
        }
        const isCurrent = e.head?.kind === 'call' && e.head.name === 'current';
        const isNamed = !e.head && e.steps[0] === '/';
        const isPlain = e.steps.every((step) => typeof step === 'string');
        if (!isPlain || (e.head && !isCurrent) || (isCurrent || isNamed) !== isOwn) return [];
        const item = e.steps.reduce(next, isCurrent ? own : isNamed ? undefined : entry);
        if (item?.kind !== 'question') return [];
        // Not the answers of all entries, nor a way that leads to nothing.
        const isOne = isNamed
            ? next(undefined, e.steps[1]!)!.kind !== 'repeat'
            : !isCurrent || e.steps.join('') === `/${relativePath(pathOf(own), pathOf(item))}`;
        return isOne ? [item, numberedIn(book, item)] : [];
    };
    /** Whether a condition compares something with itself as long as `entry` is the one answer of the own entry. */
    const isWithItself = (e: Expression, entry: Item): boolean => {
        const inner = (part: Expression) => isWithItself(part, entry);
        const isSame = (one: Expression, other: Expression) => {
            const looked = askedIn(one, entry, false);
            const its = repeatsOf(entry)[0]!;
            return askedIn(other, entry, true).some(
                (x) => x && repeatsOf(x)[0] === its && looked.includes(x),
            );
        };
        const areSame = (one: Expression, other: Expression) => isSame(one, other) || isSame(other, one);
        switch (e.kind) {
            case 'binary':
                return (
                    (/^(!?=|[<>]=?|-)$/.test(e.operator) && areSame(e.left, e.right)) ||
                    inner(e.left) ||
                    inner(e.right)
                );
            case 'minus':
                return inner(e.of);
            case 'brackets':
                return inner(e.inside);
            case 'call':
                return (
                    (LOOKS_FOR.test(e.name) && e.args.length === 2 && areSame(e.args[0]!, e.args[1]!)) ||
                    e.args.some(inner)
                );
        }
        return false;
    };
    /** Whether a condition behind a repeat leaves one entry: [position() = 2], [idx = ${idx} - 1]. */
    const picksOne = (e: Expression, repeat: Item): boolean => {
        const its = bare(e);
        if (its.kind !== 'binary') return false;
        const sides = [its.left, its.right].map(bare);
        if (its.operator === 'and') return sides.some((side) => picksOne(side, repeat));
        const isNumber = (side: Expression) =>
            side.kind !== 'binary' && askedIn(side, repeat, false).includes(repeat);
        return its.operator === '=' && sides.some(isNumber);
    };
    /** Whether a path, in which no [ ] stand behind this repeat, leads to one entry of it: to that of the formula. */
    const keepsTo = (steps: Path['steps'], repeat: Item): boolean =>
        isInside(own, repeat) && typeof steps[steps.indexOf(repeat.name) + 1] !== 'object';
    /**
     * From inside an entry, count(${name}[. = ${name}]) looks at the one name of this entry. Its [ ] only make sense
     * for the names of all entries: for those the path begins with the repeat, ${member}[name = ${name}].
     */
    const fromRepeat = (
        e: Path,
        taker: string,
    ): { path: Path; isKnown: boolean; name: string; entries: string } | undefined => {
        const at = e.steps.findIndex((step) => typeof step !== 'string');
        const entry = e.steps.slice(0, at).reduce(next, undefined as Item | undefined);
        const repeat = repeatsOf(entry)[0];
        if (at < 0 || entry?.kind !== 'question' || !repeat || !isInside(own, repeat)) return undefined;
        const named = next(undefined, e.steps[1]!)!;
        // ${member}/name is the one name of this entry too, if that repeat stands in no other. Of ${member}/illness/what
        // it is not known whether those of all members are meant.
        if (named.kind === 'repeat' && (named !== repeat || !isFromTop(named))) return undefined;
        const condition = e.steps[at] as Expression;
        if (!isWithItself(condition, entry)) return undefined;
        let behind = e.steps.slice(at + 1);
        let isKnown = behind.every((step) => typeof step === 'string');
        const from = (to: Item) => relativePath(pathOf(repeat), pathOf(to));
        const moved = mapExpression(condition, (part) => {
            if (part.kind === 'call' && part.name === 'position')
                return part.args[0] && writeExpression(part.args[0]) === '.' ? { ...part, args: [] } : part;
            if (part.kind !== 'path') return part;
            if (part.steps.some((step) => typeof step !== 'string')) isKnown = false;
            if (part.head || part.steps[0] === '/') return part;
            const to = part.steps.reduce(next, entry as Item | undefined);
            if (!to) isKnown = false;
            return to ? pathTo(from(to)) : part;
        });
        const word = `${e.steps[1] as string}all`;
        names.set(word, repeat.name);
        let way = taker === 'count' && !behind.length ? [] : ['/', ...pathTo(from(entry)).steps];
        // On a phone kind/../share leads nowhere.
        while (way.length && behind[0] === '/' && behind[1] === '..') {
            way = way.slice(0, -2);
            behind = behind.slice(2);
        }
        const path: Path = { kind: 'path', head: null, steps: ['/', word, moved, ...way, ...behind] };
        // On a phone ${member}[…]/illness/cost keeps to the illness in which the formula stands, and behind what else
        // stands there .. leads nowhere.
        const last = behind.reduce(next, way.length ? entry : repeat);
        const its = repeatsOf(last)[0];
        const keeps = isFromTop(repeat) && !!its && its !== repeat && keepsTo(path.steps, its);
        if (keeps || behind.includes('..')) isKnown = false;
        const entries = `\${${repeat.name}}[${from(entry)} = current()/${relativePath(pathOf(own), pathOf(entry))}]`;
        isKnown &&= !!taker || picksOne(moved, repeat);
        return { path, isKnown, name: entry.name, entries };
    };
    /** The way from an entry to `item`, which begins with `named`. */
    const wayTo = (
        named: Item,
        item: Item,
        entry: Item,
        said: readonly unknown[],
        isOfAll: boolean,
        isOne: boolean,
    ): Way => {
        const around = repeatsOf(own.parent);
        const isWhole = named === item && item.kind === 'repeat';
        const repeat = repeatsOf(entry)[0];
        const its = repeatsOf(item)[0];
        if (isFromTop(named)) {
            const isAmong = !!repeat && !!its && (its === repeat || isInside(repeat, its));
            if (!isAmong || !isOfAll) return 'right';
            // Among the conditions for a member, max(${age}) is only the age of this one. On a phone count(${member})
            // is not the number of members either, unless it is all that a condition is about.
            return isWhole ? { text: allOf(item, entry), isMinor: true } : 'unknown';
        }
        /** By way of this group or repeat the converter goes. */
        let both = own.parent!;
        while (!isInside(named, both)) both = both.parent!;
        const isFilter = column === 'choice_filter';
        const leadsToBoth = entry.depth === own.depth && isInside(entry, both);
        const fromOwn = `current()/${isWhole && isInside(own, item) ? allOf(item, own) : relativePath(pathOf(own), pathOf(named))}`;
        if (!repeat) return 'unknown';
        const isOwn = isInside(own, repeat);
        /** Those of which the answer in the same entry is meant. */
        const same = repeatsOf(item.parent).filter((one) => one === entry || isInside(entry, one));
        const isNearer =
            !(isOfAll && isInside(item, repeat)) &&
            repeatsOf(item.parent).filter((one) => isInside(own, one)).length > same.length;
        if (isNearer && isFilter) return 'right';
        // Before the [ ] stands a single answer then, that of the entry with the formula.
        if (isOwn && !isNearer && isOne) return isFilter ? 'right' : 'unknown';
        const isIts = its === repeat || (isInside(repeat, its!) && !isInside(own, its!));
        if ((isIts || named === repeat) && isOfAll) {
            const all = around.find((one) => isInside(repeat, one)) ?? null;
            if ((repeatsOf(both)[0] ?? null) === all && (isFilter || leadsToBoth)) return 'right';
            const up = relativePath(pathOf(entry), pathOf(all));
            return { text: up + pathOf(named).slice(pathOf(all).length) };
        }
        const isAround = isWhole && (entry === item || isInside(entry, item));
        const way = isAround ? allOf(item, entry) : relativePath(pathOf(entry), pathOf(named));
        // Whether all of them are meant or that of the entry with the formula is not known.
        if (isNearer) return isOfAll && !isWhole ? 'unknown' : { text: fromOwn };
        // Two answers in one condition can be those of two entries, if there are two. Those of the entry that is
        // looked at can stand there without ${…}.
        if (repeatsOf(item).includes(repeat)) {
            if (!isOwn && said.includes(item)) return 'unknown';
            if (isOwn && said.length) {
                // There every ${name} is the answer of the entry with the formula.
                if (isFilter && said.some((one) => one !== 'another')) return 'right';
                const isSaid = its === repeat && (said.includes(item) || said.includes('position'));
                if (isSaid) return { text: fromOwn };
                // max(current()/../cost) is the one cost of the own entry, and not the highest.
                return isOfAll && !isWhole && isInside(own, its!) ? 'unknown' : { text: way, own: fromOwn };
            }
        }
        const isRight = isFilter
            ? same.every((one) => one !== entry && isInside(own, one))
            : leadsToBoth && !same.some((one) => isInside(one, both));
        return isRight ? 'right' : { text: way };
    };
    /**
     * A condition in [ ], piece by piece: what one of them says does not tell what a name in another means.
     * `isOne`: the [ ] stand behind a question, and not behind a repeat.
     */
    const lookThrough = (e: Expression, entry: Item | undefined, isOne = false): Expression => {
        if (e.kind === 'binary' && /^(and|or)$/.test(e.operator))
            return {
                ...e,
                left: lookThrough(e.left, entry, isOne),
                right: lookThrough(e.right, entry, isOne),
            };
        if (e.kind === 'brackets') return { ...e, inside: lookThrough(e.inside, entry, isOne) };
        if (e.kind === 'call' && e.name === 'not')
            return { ...e, args: e.args.map((arg) => lookThrough(arg, entry, isOne)) };
        if (!entry) return look(e, entry);
        const said = [...saidOf(e, entry), ...(namedOf(e, entry).length > 1 ? ['another'] : [])];
        return look(e, entry, said, '', isOne);
    };
    /**
     * `entry`: behind what the [ ] stand; null outside of them, and undefined where that is not known. `taker`: the
     * function that takes all answers to which a path leads. For the others see lookThrough() and wayTo().
     */
    const look = (
        e: Expression,
        entry: Item | null | undefined,
        said: readonly unknown[] = [],
        taker = '',
        isOne = false,
    ): Expression => {
        const inner = (part: Expression) => look(part, entry, said, '', isOne);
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
                    const to = look(
                        arg,
                        isRight ? undefined : entry,
                        said,
                        isPath && takesAll ? e.name : '',
                        isOne,
                    );
                    if (parts.length > known && isPath) around = parts.pop();
                    // What the [ ] in there name does not belong to the path that comes next.
                    if (isRight && entry === null) lost = [];
                    return to;
                });
                const call = { ...e, args };
                if (around)
                    parts.push(
                        around.own || !around.example
                            ? around
                            : { ...around, example: asWritten(call, names) },
                    );
                return call;
            }
        }
        const moved = entry === null && !e.head && e.steps[0] === '/' ? fromRepeat(e, taker) : undefined;
        const begun = moved?.path ?? e;
        const word = begun.steps[1] as string;
        const isNamed = !e.head && e.steps[0] === '/' && names.has(word);
        const named = isNamed ? next(undefined, word) : undefined;
        let item = e.head || isNamed ? undefined : entry === null ? own : entry;
        const isTop = !!named && isFromTop(named);
        /** Whether the way so far leads to one answer: from inside an entry, ${member}/name is that of this entry. */
        const isSingle = (i: number) =>
            isNamed &&
            item?.kind !== 'repeat' &&
            begun.steps
                .slice(0, i)
                .every(
                    (one) => typeof one === 'string' && (isTop || next(undefined, one)?.kind !== 'repeat'),
                );
        const steps = begun.steps.map((step, i) => {
            item = next(item, step);
            return typeof step === 'string'
                ? step
                : lookThrough(step, e.head ? undefined : item, isSingle(i));
        });
        if (isNamed && entry) {
            const way = named && item ? wayTo(named, item, entry, said, !!taker, isOne) : 'right';
            if (way === 'right') return { ...e, steps };
            const isKnown = way !== 'unknown';
            const from = (start: string): Expression => {
                // Behind "." no [ ] can be read.
                const text = start === '.' && typeof steps[2] === 'object' ? `../${named!.name}` : start;
                return { kind: 'path', head: { kind: 'constant', text }, steps: steps.slice(2) };
            };
            const both = isKnown && way.own && [way.text, way.own].map((to) => asWritten(from(to), names));
            if (!isKnown || !way.isMinor)
                lost.push({
                    word,
                    name: item!.name,
                    isKnown,
                    ...(both && { both: { example: both[0]!, own: both[1]! } }),
                });
            return isKnown && !way.own ? from(way.text) : { ...e, steps };
        }
        const path = { ...e, steps };
        if (moved) {
            const known = moved.isKnown && lost.every((one) => one.isKnown && !one.both);
            const first = e.steps[1] as string;
            parts.push({
                word: first,
                name: moved.name,
                with: [first, ...lost.map((one) => one.word)],
                example: known ? asWritten(path, names) : '',
                entries: moved.entries,
            });
            lost = [];
            return known ? path : e;
        }
        if (entry === null && lost.length) {
            const { name, word: first, both } = lost.find((one) => one.both) ?? lost[0]!;
            const all = [word, ...lost.map((one) => one.word)];
            // On a phone, ${member}[…]/illness/cost keeps to the illness in which the formula stands.
            const its = repeatsOf(item)[0];
            const keeps = isTop && !!its && its !== named && keepsTo(begun.steps, its);
            if (!keeps && lost.every((one) => one.isKnown))
                parts.push({ word: first, name, with: all, example: asWritten(path, names), ...both });
            lost = [];
        }
        return path;
    };
    const right = look(tree, null);
    return {
        parts,
        right:
            parts.length && !parts.some((part) => part.own || !part.example) ? asWritten(right, names) : text,
    };
}

/**
 * From where the converter goes: how many times a repeat comes stands beside the repeat, and what is said about a row
 * of a shared list in the innermost group or repeat that holds all of its answers.
 */
export function placeOf(question: Item, column: string, book: Workbook): Item {
    if (column === 'repeat_count') return { ...question, kind: 'question', name: `${question.name}_count` };
    if (!/^(create_if|update_if|entity_id|label)$/.test(column)) return question;
    const answers = writtenOf(book)
        .map(({ list }) => savedIn(book, list).map(({ item }) => item))
        .find((items) => items.some(({ id }) => id === question.id))
        ?.filter((item) => !item.disabled);
    const holdsAll = (one: Item) => (answers ?? []).every((item) => isInside(item, one));
    let around = question.parent;
    while (around && !holdsAll(around)) around = around.parent;
    const depth = around ? around.depth + 1 : 0;
    const meta: Item = { ...question, kind: 'group', name: 'meta', parent: around, depth };
    const entity: Item = { ...meta, name: 'entity', parent: meta, depth: depth + 1 };
    return { ...question, name: column, parent: entity, depth: depth + 2 };
}

/** The way to all entries of a repeat from inside one of them. */
export const allOf = (repeat: Item, from: Item): string =>
    `${relativePath(pathOf(from), pathOf(repeat.parent))}/${repeat.name}`;

const pathOf = (item: Item | null): string => (item ? `${pathOf(item.parent)}/${item.name}` : '/data');
