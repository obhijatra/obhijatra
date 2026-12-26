// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { loadForm } from '@getodk/xforms-engine';
import {
    dateText,
    dateTimeText,
    decimalDateTime,
    decimalTime,
    formatMoment,
    nowText,
    numberIn,
} from './moments';
import { FROM_QUESTION } from './functions';
import { fromQuestion, type ListQuestion, type ListTools } from './offers';
import { patternOf } from './pattern';

/**
 * How values turn into numbers, dates and patterns is decided within the engine, in its functions; `number()` is
 * the one it uses itself for every `+`, `<` and `=`. The functions that JavaRosa understands otherwise are
 * replaced there, once for all forms, so that they hold wherever a rule uses them: in calculations, in conditions
 * on other lists, within `if()`, on either side of a comparison. What functions.ts rewrites is the form's words.
 */

type Rows = ReturnType<ListTools['rowsOf']>;

/** A value in the engine, as far as it is used here. */
interface Value {
    /** What the whole expression is about. */
    readonly evaluationContextNode: Rows[number];
    readonly type: 'NODE' | 'STRING' | 'NUMBER' | 'BOOLEAN';
    toString(): string;
    toNumber(): number;
}

interface Argument {
    evaluate(context: Value): Value;
}

type Work<T> = (context: Value, args: readonly Argument[]) => T;
type EngineFunction = object;
type FunctionKind<T> = new (
    name: string,
    signature: readonly { arityType: 'required' | 'optional' }[],
    work: Work<T>,
) => EngineFunction;

interface Library {
    readonly implementations: Map<string, EngineFunction>;
}

interface Functions {
    readonly defaultFunctionLibraries: readonly Library[];
    getDefaultImplementation(name: string): EngineFunction | null;
}

/** The smallest form there is; its record leads to the functions, which all forms share. */
const EMPTY_FORM = `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"><h:head><h:title/>
<model><instance><data id="empty"><a/></data></instance><bind nodeset="/data/a"/></model></h:head><h:body/></h:html>`;

interface Evaluator {
    readonly xpathEvaluator: { readonly functions: Functions };
    evaluateNodes(path: string, options?: { contextNode?: ListQuestion }): { readonly value: Rows | null };
}

/** What a question holds, as the engine looks at it to say whether it is answered as it has to be. */
interface Answered {
    isAttached(): boolean;
    isBlank(): boolean;
}

interface EmptyRecord {
    readonly evaluator: Evaluator;
    readonly instanceNode: {
        readonly constructor: new (parent: object, parts: object) => ReturnType<ListTools['make']>;
    };
    readonly currentState: { readonly children: readonly Answered[] };
}

async function emptyRecord(): Promise<EmptyRecord> {
    const form = await loadForm(EMPTY_FORM);
    if (form.status === 'failure') throw form.error;
    return form.createInstance().root as unknown as EmptyRecord;
}

/** Lets a question offer more than its list has; see offers.ts. */
function completeLists({ evaluator, instanceNode }: EmptyRecord): void {
    const all = Object.getPrototypeOf(evaluator) as Evaluator;
    const { evaluateNodes } = all;
    const Row = instanceNode.constructor;
    all.evaluateNodes = function (this: Evaluator, path, options) {
        const result = evaluateNodes.call(this, path, options);
        const question = options?.contextNode;
        const offers = question?.instanceConfig?.geolocationProvider?.offers;
        const isList = question?.definition.bodyElement?.itemset?.nodes.expression === path;
        if (!offers || !isList || !result.value) return result;
        const rowsOf = (list: string) => evaluateNodes.call(this, list, options).value ?? [];
        const make = (parts: object) => new Row(instanceNode, parts);
        return { ...result, value: offers.complete(question, result.value, { rowsOf, make }) };
    };
}

/**
 * The engine first looks whether a question is answered before the question has its list, and so never sees that an
 * answer has dropped out of it. Here it looks again when the question takes its place in the record.
 */
function lookAgain({ currentState }: EmptyRecord): void {
    let all = currentState.children[0]!;
    while (!Object.hasOwn(all, 'isBlank')) all = Object.getPrototypeOf(all) as Answered;
    const { isBlank } = all;
    all.isBlank = function (this: Answered) {
        this.isAttached();
        return isBlank.call(this);
    };
}

/** What is given, as a number if it is one and otherwise as text. */
function given(context: Value, argument: Argument | undefined): string | number {
    const value = argument?.evaluate(context) ?? context;
    if (value.type === 'BOOLEAN') return '';
    return value.type === 'NUMBER' ? value.toNumber() : value.toString();
}

const patterns = new Map<string, RegExp>();

/** A pattern that is put together from answers, or comes from a list, is first seen here. */
function newPattern(pattern: string): RegExp {
    try {
        return patternOf(pattern);
    } catch (e) {
        throw new SyntaxError(`${pattern}: ${(e as Error).message}`);
    }
}

function matches(text: string, pattern: string): boolean {
    const known = patterns.get(pattern) ?? newPattern(pattern);
    patterns.set(pattern, known);
    return known.test(text);
}

function replaceIn(functions: Functions): void {
    /** A function of the same kind as one that the engine has. */
    const add = <T>(name: string, like: string, args: number, work: Work<T>) => {
        const Kind = functions.getDefaultImplementation(like)!.constructor as FunctionKind<T>;
        const libraries = functions.defaultFunctionLibraries;
        const library = libraries.find((l) => l.implementations.has(name)) ?? libraries[0]!;
        const arityType = name === 'number' ? 'optional' : 'required';
        const signature = Array.from({ length: args }, () => ({ arityType }) as const);
        library.implementations.set(name, new Kind(name, signature, work));
    };
    const text = (name: string, args: number, work: Work<string>) => add(name, 'concat', args, work);
    const number = (name: string, work: Work<number>) => add(name, 'pi', 1, work);

    number('number', (context, [a]) => {
        const value = a?.evaluate(context) ?? context;
        const isText = value.type === 'NODE' || value.type === 'STRING';
        return isText ? numberIn(value.toString()) : value.toNumber();
    });
    text('today', 0, () => nowText().slice(0, 10));
    text('now', 0, nowText);
    text('date', 1, (context, [a]) => dateText(given(context, a)));
    text('date-time', 1, (context, [a]) => dateTimeText(given(context, a)));
    for (const name of ['format-date', 'format-date-time']) {
        text(name, 2, (context, [a, format]) =>
            formatMoment(given(context, a), format!.evaluate(context).toString()),
        );
    }
    number('decimal-date-time', (context, [a]) => decimalDateTime(given(context, a)));
    number('decimal-time', (context, [a]) => decimalTime(given(context, a)));
    add(FROM_QUESTION, 'instance', 1, (context, [path]) =>
        fromQuestion(context.evaluationContextNode, path!.evaluate(context).toString()),
    );
    add('regex', 'not', 2, (context, [a, pattern]) =>
        matches(a!.evaluate(context).toString(), pattern!.evaluate(context).toString()),
    );
}

let taught: Promise<void> | null = null;

/** To be awaited before a form is given to the engine. */
export function teachEngine(): Promise<void> {
    taught ??= emptyRecord().then((record) => {
        replaceIn(record.evaluator.xpathEvaluator.functions);
        completeLists(record);
        lookAgain(record);
    });
    return taught;
}
