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
import { namesDot, patternOf } from './pattern';
import { alsoHidden, readLikeJavaRosa, type Nodes, type Value } from './reading';
import { JAVAROSA } from './xml';

/**
 * How values turn into numbers, dates and patterns is decided within the engine, in its functions; `number()` is
 * the one it uses itself for every `+`, `<` and `=`. The functions that JavaRosa understands otherwise are
 * replaced there, once for all forms, so that they hold wherever a rule uses them: in calculations, in conditions
 * on other lists, within `if()`, on either side of a comparison. What functions.ts rewrites is the form's words;
 * how rules read the answers in a record is in reading.ts.
 */

type Rows = ReturnType<ListTools['rowsOf']>;
/** What an expression is about. */
type Context = Nodes<Rows[number]>;

interface Argument {
    evaluate(context: Context): Value;
}

type Given = [context: Context, args: readonly Argument[]];
type Work<T> = (...given: Given) => T;
type Arity = 'required' | 'optional' | 'variadic';
interface EngineFunction {
    call: Work<Value>;
}
type FunctionKind<T> = new (
    name: string,
    signature: readonly { arityType: Arity }[],
    work: Work<T>,
) => EngineFunction;

interface Library {
    readonly implementations: Map<string, EngineFunction>;
}

interface Functions {
    readonly defaultFunctionLibraries: readonly Library[];
    getDefaultImplementation(name: string): EngineFunction | null;
    getImplementation(
        context: Context,
        name: { namespaceURI: string; localName: string },
    ): EngineFunction | null;
}

/** The smallest form there is; its record leads to the functions, which all forms share. */
const EMPTY_FORM = `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"><h:head><h:title/>
<model><instance><data id="empty"><a/></data></instance><bind nodeset="/data/a"/></model></h:head><h:body/></h:html>`;

interface Evaluator {
    readonly xpathEvaluator: {
        readonly functions: Functions;
        getEvaluationContext(node: object, names: null): { currentContext(): Context };
    };
    evaluateNodes(path: string, options?: { contextNode?: ListQuestion }): { readonly value: Rows | null };
}

/** What a question holds, as the engine looks at it to say whether it is answered as it has to be. */
interface Answered {
    isAttached(): boolean;
    isBlank(): boolean;
}

/** Everything in a record, but not the rows of lists. */
interface Spoken {
    getActiveLanguage(): unknown;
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
function given(context: Context, argument: Argument | undefined): string | number {
    const value = argument?.evaluate(context) ?? context;
    if (value.type === 'BOOLEAN') return '';
    return value.type === 'NUMBER' ? value.toNumber() : value.toString();
}

type Fits = (text: string) => boolean;

const patterns = new Map<string, Fits>();

/** A pattern that is put together from answers, or comes from a list, is first seen here. */
function newPattern(pattern: string): Fits {
    try {
        const whole = patternOf(pattern);
        const asKept = (text: string) => whole.test(text);
        return namesDot(pattern) ? (text) => asKept(text) || asKept(text.normalize('NFC')) : asKept;
    } catch (e) {
        throw new SyntaxError(`${pattern}: ${(e as Error).message}`);
    }
}

function matches(text: string, pattern: string): boolean {
    const known = patterns.get(pattern) ?? newPattern(pattern);
    patterns.set(pattern, known);
    return known(text);
}

/** An argument that has been worked out already. */
const known = <T extends Partial<Value>>(value: T): Argument => ({
    evaluate: () => value as unknown as Value,
});

/** `indexed-repeat()` counts all entries, also hidden ones, and takes an index that says nothing for the first. */
function indexed(context: Context, args: readonly Argument[]): readonly Argument[] {
    return args.map((a, at) => {
        if (at === 0) return a;
        if (at % 2 === 1) return known(alsoHidden(() => a.evaluate(context)));
        const index = Math.trunc(a.evaluate(context).toNumber());
        return known({ toNumber: () => Math.max(index || 1, 1) });
    });
}

/** `join()` strings the entries of one path together. Each of several texts keeps its place, also an empty one. */
function joined(context: Context, args: readonly Argument[], nothing: Value): readonly Argument[] {
    if (args.length < 3) return args;
    const values = args.map((a) => a.evaluate(context));
    return values.map((v) => known(v.type === 'NODE' && !(v as Nodes).first() ? nothing : v));
}

/** The first of several values that is not empty, as it is: a number stays a number, and "no" stays "no". */
function firstFilled(context: Context, args: readonly Argument[], nothing: Value): Value {
    for (const argument of args) {
        const value = (argument.evaluate(context) as Nodes).first();
        if (value && value.toString() !== '') return value;
    }
    return nothing;
}

type Tools = ReturnType<typeof toolsFor>;

function toolsFor(functions: Functions) {
    /** A function of the same kind as one that the engine has. */
    const add = <T>(name: string, like: string, arity: readonly Arity[], work: Work<T>) => {
        const Kind = functions.getDefaultImplementation(like)!.constructor as FunctionKind<T>;
        const libraries = functions.defaultFunctionLibraries;
        const library = libraries.find((l) => l.implementations.has(name)) ?? libraries[0]!;
        const signature = arity.map((arityType) => ({ arityType }));
        library.implementations.set(name, new Kind(name, signature, work));
    };
    const text = (name: string, arity: readonly Arity[], work: Work<string>) =>
        add(name, 'concat', arity, work);
    const number = (name: string, arity: readonly Arity[], work: Work<number>) =>
        add(name, 'pi', arity, work);
    /** Has a function of the engine work in another way; `its` is the way it had before. */
    const adapt = (known: EngineFunction, work: (its: Work<Value>, ...given: Given) => Value) => {
        const its = known.call.bind(known);
        known.call = (context, args) => work(its, context, args);
    };
    return { add, text, number, adapt };
}

/** What makes numbers, days and patterns of values. */
function replaceMakers({ add, text, number }: Tools): void {
    number('number', ['optional'], (context, [a]) => {
        const value = a?.evaluate(context) ?? context;
        const isText = value.type === 'NODE' || value.type === 'STRING';
        return isText ? numberIn(value.toString()) : value.toNumber();
    });
    text('today', [], () => nowText().slice(0, 10));
    text('now', [], nowText);
    text('date', ['required'], (context, [a]) => dateText(given(context, a)));
    text('date-time', ['required'], (context, [a]) => dateTimeText(given(context, a)));
    for (const name of ['format-date', 'format-date-time']) {
        text(name, ['required', 'required'], (context, [a, format]) =>
            formatMoment(given(context, a), format!.evaluate(context).toString()),
        );
    }
    number('decimal-date-time', ['required'], (context, [a]) => decimalDateTime(given(context, a)));
    number('decimal-time', ['required'], (context, [a]) => decimalTime(given(context, a)));
    add('regex', 'not', ['required', 'required'], (context, [a, pattern]) =>
        matches(a!.evaluate(context).toString(), pattern!.evaluate(context).toString()),
    );
}

/** What looks for something in the record, where some of it does not apply. */
function replaceFinders({ add, number, adapt }: Tools, functions: Functions, about: Context): void {
    const own = (name: string) => functions.getDefaultImplementation(name)!;
    const nothing = own('concat').call(about, []);
    readLikeJavaRosa(about, nothing);

    add(FROM_QUESTION, 'instance', ['required'], (context, [path]) =>
        fromQuestion(context.evaluationContextNode, path!.evaluate(context).toString()),
    );
    const [position, distance] = [own('position'), own('distance')];
    number('position', ['optional'], (context, args) => {
        if (args.length === 0) return position.call(context, args).toNumber();
        const [first] = args[0]!.evaluate(context) as Nodes;
        return first ? position.call(context, [known(first)]).toNumber() : 0;
    });
    number('distance', ['required', 'variadic'], (context, args) => {
        const metres = distance.call(context, args).toNumber();
        // One place is a way of no length. Between two places of which one is missing nothing can be said.
        return args.length === 1 ? metres || 0 : metres;
    });
    // A corner that is still empty is not one yet: the area is that of the others, as with `distance()`.
    adapt(own('area'), (its, context, [places]) => {
        const all = [...(places!.evaluate(context) as Nodes & Iterable<Value>)];
        return its(context, [known(all.filter((place) => place.toString().trim() !== '') as object)]);
    });
    adapt(own('indexed-repeat'), (its, context, args) => its(context, indexed(context, args)));
    adapt(own('join'), (its, context, args) => its(context, joined(context, args, nothing)));
    adapt(own('coalesce'), (_, context, args) => firstFilled(context, args, nothing));
    adapt(own('once'), (_, context, args) => firstFilled(context, [known(context), ...args], nothing));
    const ofJavaRosa = (localName: string) =>
        functions.getImplementation(about, { namespaceURI: JAVAROSA, localName })!;
    adapt(ofJavaRosa('itext'), (its, context, args) => {
        // What has read the language is worked out again when it changes.
        (context.evaluationContextNode as Partial<Spoken>).getActiveLanguage?.();
        return its(context, args);
    });
    adapt(ofJavaRosa('choice-name'), (its, context, args) => {
        const values = args.map((a) => known(a.evaluate(context)));
        // It looks up the question that offers the choice, which may not apply.
        return alsoHidden(() => its(context, values));
    });
}

let taught: Promise<void> | null = null;

/** To be awaited before a form is given to the engine. */
export function teachEngine(): Promise<void> {
    taught ??= emptyRecord().then((record) => {
        const { xpathEvaluator } = record.evaluator;
        const { functions } = xpathEvaluator;
        const tools = toolsFor(functions);
        replaceMakers(tools);
        replaceFinders(tools, functions, xpathEvaluator.getEvaluationContext(record, null).currentContext());
        completeLists(record);
        lookAgain(record);
    });
    return taught;
}
