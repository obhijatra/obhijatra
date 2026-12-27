// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The small part of vitest that the shared tests use, for a page in a real browser.

type Work = () => unknown;

interface Test {
    name: string;
    work: Work;
}

export interface Report {
    passed: number;
    failed: { name: string; error: string }[];
}

const tests: Test[] = [];
const path: string[] = [];

export function describe(name: string, define: () => void): void {
    path.push(name);
    define();
    path.pop();
}

export const it = Object.assign(
    (name: string, work: Work) => void tests.push({ name: [...path, name].join(' > '), work }),
    {
        each: (rows: unknown[]) => (name: string, work: (...args: never[]) => unknown) => {
            for (const row of rows) {
                const args = (Array.isArray(row) ? row : [row]) as never[];
                it(`${name} ${String(args[0]).slice(0, 40)}`, () => work(...args));
            }
        },
    },
);

export async function runAll(): Promise<Report> {
    const report: Report = { passed: 0, failed: [] };
    for (const { name, work } of tests) {
        try {
            await work();
            report.passed++;
        } catch (e) {
            report.failed.push({ name, error: e instanceof Error ? (e.stack ?? e.message) : String(e) });
        }
    }
    return report;
}

function fail(what: string, got: unknown, wanted: unknown): never {
    throw new Error(`${what}: got ${show(got)}, wanted ${show(wanted)}`);
}

const show = (v: unknown) =>
    v instanceof Error ? String(v) : (JSON.stringify(v) ?? String(v)).slice(0, 500);

/** Deep equality; with part true, objects in got may have more fields than wanted. */
function same(got: unknown, wanted: unknown, part: boolean): boolean {
    if (Object.is(got, wanted)) return true;
    if (typeof got !== 'object' || typeof wanted !== 'object' || !got || !wanted) return false;
    if (
        ArrayBuffer.isView(got) !== ArrayBuffer.isView(wanted) ||
        Array.isArray(got) !== Array.isArray(wanted)
    ) {
        return false;
    }
    const [a, b] = [got as Record<string, unknown>, wanted as Record<string, unknown>];
    const names = Object.keys(b);
    const exact = !part || Array.isArray(b);
    if (exact && Object.keys(a).filter((k) => a[k] !== undefined).length !== names.length) return false;
    return names.every((k) => same(a[k], b[k], part));
}

function thrown(work: () => unknown): unknown {
    try {
        work();
    } catch (e) {
        return e ?? new Error('nothing');
    }
    return undefined;
}

function matches(e: unknown, wanted?: string | (new (...a: never[]) => Error)): boolean {
    if (!(e instanceof Error) && !(e instanceof DOMException)) return false;
    if (wanted === undefined) return true;
    return typeof wanted === 'string' ? e.message.includes(wanted) : e instanceof wanted;
}

function matchers(got: unknown, not: boolean) {
    const check = (what: string, good: boolean, wanted?: unknown) => {
        if (good === not) fail(`${not ? 'not ' : ''}${what}`, got, wanted);
    };
    return {
        toBe: (w: unknown) => check('toBe', Object.is(got, w), w),
        toEqual: (w: unknown) => check('toEqual', same(got, w, false), w),
        toMatchObject: (w: unknown) => check('toMatchObject', same(got, w, true), w),
        toBeNull: () => check('toBeNull', got === null),
        toBeDefined: () => check('toBeDefined', got !== undefined),
        toBeLessThan: (w: number) => check('toBeLessThan', (got as number) < w, w),
        toBeGreaterThan: (w: number) => check('toBeGreaterThan', (got as number) > w, w),
        toMatch: (w: RegExp) => check('toMatch', w.test(got as string), String(w)),
        toContain: (w: never) => check('toContain', (got as string | unknown[]).includes(w), w),
        toThrow: (w?: string | (new (...a: never[]) => Error)) =>
            check('toThrow', matches(thrown(got as () => unknown), w), String(w)),
    };
}

export const expect = (got: unknown) => ({
    ...matchers(got, false),
    not: matchers(got, true),
    rejects: {
        toThrow: async (w?: string | (new (...a: never[]) => Error)) => {
            const e = await rejection(got);
            if (!matches(e, w)) fail('rejects.toThrow', e, String(w));
        },
        toMatchObject: async (w: unknown) => matchers(await rejection(got), false).toMatchObject(w),
    },
});

function rejection(work: unknown): Promise<unknown> {
    return (work as Promise<unknown>).then(
        (value) => fail('rejects', value, 'a rejection'),
        (e: unknown) => e,
    );
}
