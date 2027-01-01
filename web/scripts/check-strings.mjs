// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Checks the wording in strings/; see strings/README.md for how to call it.

import { createHash } from 'node:crypto';
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { parse, placeholders } from '../src/lib/i18n/message.ts';

const STRINGS = new URL('../../strings/', import.meta.url);
const SERVER = new URL('../../server/internal/', import.meta.url);

const readJson = (url) => {
    const text = readFileSync(url, 'utf8');
    const twice = repeated(text);
    // JSON would keep the last one and say nothing.
    if (twice.length) throw new Error(`${twice.join(', ')} is there twice`);
    return JSON.parse(text);
};
const mark = (text) => createHash('sha256').update(text).digest('hex').slice(0, 16);

/** Keys that a flat JSON file, one key to a line, holds more than once. */
export function repeated(text) {
    const keys = [...text.matchAll(/^ {2}"([^"]+)":/gm)].map((m) => m[1]);
    return keys.filter((k, i) => keys.indexOf(k) !== i);
}

export function areas() {
    const names = readdirSync(STRINGS)
        .map((f) => /^(.+)\.(en|bn)\.json$/.exec(f)?.[1])
        .filter(Boolean);
    return [...new Set(names)].sort();
}

/** Compares one area's two files and returns what is wrong with them, in words. */
export function compare(area, en, bn) {
    const wrong = [];
    const seen = (key, text, language) => {
        if (typeof text !== 'string' || !text.trim()) {
            wrong.push(`${area}.${language}: ${key} is empty or not a text`);
            return null;
        }
        try {
            return placeholders(parse(text)).join(', ');
        } catch (e) {
            wrong.push(`${area}.${language}: ${key}: ${e.message}`);
            return null;
        }
    };
    for (const key of new Set([...Object.keys(en), ...Object.keys(bn)])) {
        if (!/^[a-z][a-z0-9_]*$/.test(key)) wrong.push(`${area}: ${key} is not snake_case`);
        if (!(key in bn)) wrong.push(`${area}.bn: ${key} is missing`);
        else if (!(key in en)) wrong.push(`${area}.en: ${key} is missing`);
        else {
            const a = seen(key, en[key], 'en');
            const b = seen(key, bn[key], 'bn');
            if (a !== null && b !== null && a !== b) {
                wrong.push(`${area}: ${key} fills in {${a}} in English and {${b}} in Bangla`);
            }
            // Codes and names such as XLSForm2 or HH-0104 keep their own digits.
            if (/(^|[\s(“])[0-9]+([\s)।,.”%]|$)/.test(String(bn[key]).replace(/=\d+/g, ''))) {
                wrong.push(`${area}.bn: ${key} has English digits`);
            }
        }
    }
    return wrong;
}

/** Files whose codes are no errors but have wording of their own, and the area that holds it. */
const OTHER_CODES = {
    'server/internal/xform/compare.go': 'changes',
    // Why a record cannot be read goes into the server's log; people are told record_unreadable.
    'server/internal/xform/read.go': null,
    // What the server tells a participant of a live session.
    'server/internal/live/events.go': 'live',
    'server/internal/live/service.go': 'live',
    'server/internal/live/totals.go': 'live',
    // What it tells somebody who answers by a link (contracts/public-v1.md, section 7).
    'server/internal/links/handler.go': 'public',
    'server/internal/links/open.go': 'public',
    'server/internal/links/take.go': 'public',
    'server/internal/links/ticket.go': 'public',
};

/** What stands before a code in the keys of an area. */
const BEFORE = { public: 'why_' };

/** Codes that stay inside the server: it answers with another one. */
const INSIDE = ['command_invalid'];

/** The ways in which the server's code names an error code. */
const ERROR_CODES = new RegExp(
    [
        /\bCode:\s*"([a-z0-9_]+)"/,
        /\b[Ii]nvalid\([^,()]+,\s*"([a-z0-9_]+)"\)/,
        /\bwrong\([^,()]+,\s*"([a-z0-9_]+)"\)/,
        /\b(?:Refused|BadQuery|BadOption)\{[^{}]*,\s*"([a-z0-9_]+)"\}/,
        /\bFields:\s*map\[string\]string\{[^{}]*:\s*"([a-z0-9_]+)"\}/,
        /\bBlocks = append\([^,()]+,\s*"([a-z0-9_]+)"\)/,
        /\br\.refuse\("([a-z0-9_]+)"/,
        // Other errors are sentences, so they have spaces.
        /\berrors\.New\("([a-z0-9]+(?:_[a-z0-9]+)+)"\)/,
    ]
        .map((r) => r.source)
        .join('|'),
    'g',
);

/** The ways in which it names what somebody did, for the audit log. */
const ACTIONS =
    /(?:\bAction:|\baction(?:, [\w.]+)? :?=|\.log\([^"\n]*|\bs\.(?:one|bulk|decide)\([^"\n]*)\s*"([a-z]+\.[a-z_]*[a-z])"/g;

/** The codes in one file of the server that people see in words. */
export function codesIn(source, path) {
    const area = path in OTHER_CODES ? OTHER_CODES[path] : 'errors';
    const errors = [...source.matchAll(ERROR_CODES)].map((m) => m.slice(1).find(Boolean));
    const actions = [...source.matchAll(ACTIONS)].map((m) => `act_${m[1].replace('.', '_')}`);
    return [
        ...errors
            .filter((c) => area && !INSIDE.includes(c))
            .map((c) => ({ area, code: (BEFORE[area] ?? '') + c, path })),
        ...actions.map((code) => ({ area: 'people', code, path })),
    ];
}

/** All of them, with the area of the wording and the file. */
export function serverCodes() {
    const codes = new Map();
    for (const folder of readdirSync(SERVER, { withFileTypes: true })) {
        if (!folder.isDirectory()) continue;
        const inside = new URL(`${folder.name}/`, SERVER);
        for (const file of readdirSync(inside)) {
            if (!file.endsWith('.go') || file.endsWith('_test.go')) continue;
            const source = readFileSync(new URL(file, inside), 'utf8');
            for (const c of codesIn(source, `server/internal/${folder.name}/${file}`)) {
                codes.set(`${c.area}.${c.code}`, c);
            }
        }
    }
    return codes;
}

export function check() {
    const wrong = [];
    for (const area of areas()) {
        const [en, bn] = ['en', 'bn'].map((l) => {
            try {
                return readJson(new URL(`${area}.${l}.json`, STRINGS));
            } catch (e) {
                wrong.push(`${area}.${l}.json: ${e.message}`);
                return null;
            }
        });
        if (en && bn) wrong.push(...compare(area, en, bn));
    }
    const worded = new Map();
    for (const { area, code, path } of serverCodes().values()) {
        if (!worded.has(area)) worded.set(area, readJson(new URL(`${area}.en.json`, STRINGS)));
        if (!(code in worded.get(area))) wrong.push(`${area}.en: no wording for ${code}, used in ${path}`);
    }
    return wrong;
}

/** Bangla texts nobody has approved as they are now. */
export function drafts() {
    const approved = readJson(new URL('STATUS.json', STRINGS)).bn;
    return areas().flatMap((area) =>
        Object.entries(readJson(new URL(`${area}.bn.json`, STRINGS)))
            .filter(([key, text]) => approved[area]?.[key]?.text !== mark(text))
            .map(([key, text]) => ({ area, key, text })),
    );
}

function approve(area, by) {
    if (!areas().includes(area) || !by) throw new Error('Usage: --approve <area> --by <name>');
    const url = new URL('STATUS.json', STRINGS);
    const status = readJson(url);
    const before = status.bn[area] ?? {};
    const on = new Date().toISOString().slice(0, 10);
    status.bn[area] = Object.fromEntries(
        Object.entries(readJson(new URL(`${area}.bn.json`, STRINGS))).map(([key, text]) => [
            key,
            before[key]?.text === mark(text) ? before[key] : { text: mark(text), by, on },
        ]),
    );
    writeFileSync(url, `${JSON.stringify(status, null, 2)}\n`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
    const option = (name) => {
        const at = process.argv.indexOf(name);
        return at < 0 ? undefined : (process.argv[at + 1] ?? '');
    };
    if (option('--approve') !== undefined) approve(option('--approve'), option('--by'));
    const wrong = check();
    for (const w of wrong) console.error(w);
    const waiting = drafts();
    if (option('--drafts') !== undefined) {
        for (const d of waiting) console.log(`${d.area}\t${d.key}\t${d.text}`);
    }
    console.log(
        `${areas().length} areas, ${waiting.length} Bangla texts are drafts, ${wrong.length} problems`,
    );
    process.exit(wrong.length ? 1 : 0);
}
