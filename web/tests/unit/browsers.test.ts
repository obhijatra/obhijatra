// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What docs/guides/browsers.md promises. That the app also works in such a browser is for
// tests/collect/trouble.spec.ts to show.
import { readdirSync, readFileSync } from 'node:fs';
import { expect, test } from 'vitest';

const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8');

test('the guide names the oldest browsers that the website is built for, and those that the converter needs', () => {
    const rows = read('../../../docs/guides/browsers.md')
        .split('\n')
        .filter((line) => /^\|.*\d/.test(line))
        .map((line) => line.match(/\d+(\.\d+)?/g));
    const built = /target: \[(.+)\]/.exec(read('../../vite.config.ts'))![1]!;
    const names = ['chrome', 'edge', 'firefox', 'safari'];
    const target = names.map((name) => new RegExp(`'${name}([\\d.]+)'`).exec(built)![1]);
    const converter =
        /Chrome and Edge (\d+), Firefox (\d+) and Safari (\d+\.\d+)/.exec(
            read('../../../converter/README.md'),
        ) ?? [];
    const [, chrome, firefox, safari] = converter;
    expect(rows).toEqual([target, [chrome, chrome, firefox, safari]]);
});

/** Newer than at least one of them. TypeScript knows these names and does not say a word. */
const TOO_NEW =
    /\.(toSorted|toReversed|toSpliced|isWellFormed|toWellFormed|withResolvers|fromAsync|showPopover|checkVisibility)\(|\b(Object|Map)\.groupBy\(|\bPromise\.try\(|\bAbortSignal\.any\(|\bURL\.(canParse|parse)\(|\.(values|keys|entries)\(\)\.(map|filter|some|every|find|take|drop|toArray|flatMap|reduce|forEach)\(/;

test('the website asks for nothing that the oldest of them lack', () => {
    const files = import.meta.glob<string>('../../src/**/*.{ts,vue}', {
        eager: true,
        query: '?raw',
        import: 'default',
    });
    expect(Object.keys(files).length).toBeGreaterThan(300);
    const wrong = Object.entries(files).filter(([, source]) => TOO_NEW.test(source));
    expect(wrong.map(([path]) => path)).toEqual([]);
});

/**
 * Rules of a style that at least one of them lacks (MDN's compatibility data; see the guide for where and
 * when it was read), if a page would be unusable or misleading without them. What only looks nicer with
 * them may be used (`text-wrap`), and the build writes nesting out in the old way.
 */
const TOO_NEW_STYLE =
    /:has\(|:(user-valid|user-invalid|popover-open|open|state)\b|@(container|scope|starting-style|property|position-try)\b|\bcontainer(-type|-name)?\s*:|\d(cqw|cqh|cqi|cqb|cqmin|cqmax)\b|\bsubgrid\b|\b(field-sizing|interpolate-size|anchor-name|position-anchor|position-area)\s*:|\b(color-mix|light-dark|anchor|round|calc-size)\(|\bcontent\s*:[^;]*['"]\s*\/|\[inert\](?!:not\(\[inert='false'\]\))/g;

/** Chrome 107 lacks `dvh`, so the line above must say the same with `vh`; one with var() replaces it even there. */
function withoutFallback(style: string): string[] {
    return [...style.matchAll(/([\w-]+)\s*:\s*([^;{}]*\d[dsl]vh\b[^;{}]*)/g)]
        .filter(
            ({ 1: property, 2: value, index }) =>
                value!.includes('var(') ||
                !new RegExp(`[\\s;{]${property}\\s*:[^;{}]*\\dvh\\b[^;{}]*;\\s*$`).test(
                    style.slice(0, index),
                ),
        )
        .map(([line]) => line);
}

test('the styles need nothing that the oldest of them lack, but those of the form builder', () => {
    // Read from the disk, for Vitest empties style sheets that are imported.
    const folder = new URL('../../src/', import.meta.url);
    const files = readdirSync(folder, { recursive: true, encoding: 'utf8' }).filter(
        (path) => /\.(css|vue)$/.test(path) && !path.startsWith('console/areas/builder/'),
    );
    const styles = files.map((path) => {
        const source = readFileSync(new URL(path, folder), 'utf8');
        const style = path.endsWith('.css') ? [source] : (source.match(/^<style[^]*?^<\/style>/gm) ?? []);
        return [path, style.join('\n').replace(/\/\*[^]*?\*\//g, '')] as const;
    });
    const wrong = styles.flatMap(([path, style]) => {
        // What stands in @supports is asked for first.
        const sure = style.replace(/@supports[^{]*\{([^{}]*\{[^{}]*\})*[^{}]*\}/g, '');
        return [...(sure.match(TOO_NEW_STYLE) ?? []), ...withoutFallback(sure)].map(
            (rule) => `${path}: ${rule}`,
        );
    });
    expect(wrong).toEqual([]);
    expect(styles.filter(([path, style]) => path.endsWith('.css') && style).length).toBeGreaterThan(8);
    expect(styles.filter(([path, style]) => path.endsWith('.vue') && style).length).toBeGreaterThan(100);
});
