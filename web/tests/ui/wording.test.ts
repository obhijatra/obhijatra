// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import bn from '../../../strings/errors.bn.json';
import en from '../../../strings/errors.en.json';
import {
    areas,
    check,
    codesIn,
    compare,
    drafts,
    repeated,
    serverCodes,
} from '../../scripts/check-strings.mjs';

test('both languages say the same things, and every server error has a text', () => {
    expect(check()).toEqual([]);
    expect(areas()).toEqual(expect.arrayContaining(['common', 'errors']));
    expect(serverCodes().size).toBeGreaterThan(20);
});

// They come from its form engine, so no code here names them.
test.each(['form_pattern_unsafe', 'repeat_full', 'rule_too_slow'])(
    'the Android app finds a text for %s',
    (code) => {
        for (const all of [en, bn]) expect(all).toHaveProperty(code);
    },
);

test('finds every way in which the server names a code', () => {
    const go = `
        return Problem{Status: 409, Code: "a_a"}
        return Invalid("name", "b"), true
        return invalid("name", "c_c")
        return Refused{"map." + strconv.Itoa(i), "d_d"}
        ErrRow = Refused{Code: "e_e"}
        return c, BadQuery{f.Field, "f"}
        return p.r.refuse("g_g", cut(e.get("ref")))
        c.Blocks = append(c.Blocks, "g_h")
        return nil, Problem{Fields: map[string]string{"files": "g_i"}, Detail: f.Name}
        ErrTitle = errors.New("h_h")
        ErrInside = errors.New("no code but a sentence")
        audit.Append(t, now, who, audit.Event{Action: "row.i_i", ObjectKind: "x"})
        action := "row.j"
        return s.log(t, by, *f, "row.k", map[string]any{"x": 1})
        return s.one(ctx, sc, authz.SubmissionReview, id, "row.l", from, nil)`;
    expect(codesIn(go, 'server/internal/x/x.go').map((c) => `${c.area}.${c.code}`)).toEqual([
        ...['a_a', 'b', 'c_c', 'd_d', 'e_e', 'f', 'g_g', 'g_h', 'g_i', 'h_h'].map((c) => `errors.${c}`),
        ...['row_i_i', 'row_j', 'row_k', 'row_l'].map((c) => `people.act_${c}`),
    ]);
    expect(serverCodes().has('people.act_list_import_stopped')).toBe(true);
});

test('a key that is there twice does not pass unseen', () => {
    expect(repeated('{\n  "a": "x",\n  "b": "x",\n  "a": "y"\n}\n')).toEqual(['a']);
});

test('finds what would go wrong on screen', () => {
    const en = { sent: '{n} sent', only_en: 'x', empty: 'x', broken: 'ok', digits: 'ok', BadKey: 'x' };
    const bn = { sent: 'পাঠানো', empty: ' ', broken: '{', digits: 'সর্বোচ্চ 25 টি', BadKey: 'x' };
    const wrong = compare('test', en, bn).join('\n');
    expect(wrong).toContain('sent fills in {n}');
    expect(wrong).toContain('only_en is missing');
    expect(wrong).toContain('empty is empty');
    expect(wrong).toContain('test.bn: broken');
    expect(wrong).toContain('digits has English digits');
    expect(wrong).toContain('BadKey is not snake_case');
});

type Texts = Record<string, string>;
const files = import.meta.glob<Texts>('../../../strings/*.json', { eager: true, import: 'default' });
const texts = (area: string, language: 'en' | 'bn') => files[`../../../strings/${area}.${language}.json`]!;
/** The names of sheets and columns of a spreadsheet, not of buttons. */
const ABOUT_SPREADSHEETS = ['converter', 'forms_guide', 'changes'];
/** What a quotation may name besides our own buttons: buttons of other programs, names inside files, examples. */
const ELSEWHERE = new Set([
    'Add',
    'Add to Dock',
    'Add to Home Screen',
    'Add to Home screen',
    'CSV UTF-8',
    'Install',
    'Install app',
    'entities',
    'geometry',
    'label',
    'name',
    'obhijatra-key',
    'settings',
    'Family/Income',
    'Household survey 2027',
    'Income',
    'Phoned the family: the age was typed wrong',
    'Question about boats added',
    // What stands in the cells of a form.
    '-',
    'Specify other',
    'disabled',
    'true',
    'yes',
]);
const quoted = (text: string) =>
    [...text.matchAll(/“([^“”{}]+)”/g)].map((m) => m[1]!).filter((q) => !q.includes('#'));

test('a button that a text names in quotation marks is called that, in both languages', () => {
    const plain = (label: string) => label.replace(/…$/, '');
    const labels = new Map<string, string[]>();
    for (const area of areas())
        for (const [key, text] of Object.entries(texts(area, 'en')))
            labels.set(plain(text), [...(labels.get(plain(text)) ?? []), plain(texts(area, 'bn')[key]!)]);
    const wrong = areas()
        .filter((area) => !ABOUT_SPREADSHEETS.includes(area))
        .flatMap((area) =>
            Object.entries(texts(area, 'en')).flatMap(([key, text]) =>
                quoted(text)
                    .filter((name) => !ELSEWHERE.has(name))
                    .filter((name) => {
                        const said = quoted(texts(area, 'bn')[key]!);
                        return !labels.get(name)?.some((bangla) => said.includes(bangla));
                    })
                    .map((name) => `${area}.${key}: ${name}`),
            ),
        );
    expect(wrong).toEqual([]);
});

test('Bangla has one word and one spelling for one thing', () => {
    // The word list in strings/README.md says which word to use instead.
    const avoided =
        /এখনও|ফরম|জিজ্ঞেস|রপ্তানি|আমদানি|আঙুলের ছাপ|সারসংক্ষেপ|প্রশাসক|তত্ত্বাবধায়ক|কার্যালয়|লেখচিত্র|বাছুন|পুরনো|উপরে|প্রজেক্ট|ব্যবহারকারী|ভার্সন|অডিট লগ|বাছ(?:া|তে|ার)(?= |$)|বারবার করা|মূল ভাষা|ফর্মের আইডি(?= |$)|(?:প্রশ্নের|গ্রুপের|রিপিটের|ফর্মের|আরও) সেটিং(?!স)|settings পাতা|Excel-এ|Excel হিসেবে/;
    const allowed = ['data.noted_username']; // The name of a user, as a phone gives it.
    const wrong = areas().flatMap((area) =>
        Object.entries(texts(area, 'bn'))
            .filter(([key]) => !allowed.includes(`${area}.${key}`))
            .filter(([, text]) => avoided.test(text))
            .map(([key, text]) => `${area}.${key}: ${text}`),
    );
    expect(wrong).toEqual([]);
    // দল is the team; a group of questions or answers is গ্রুপ.
    for (const [area, key] of [
        ['common', 'group'],
        ['data', 'group'],
        ['data', 'compare_most'],
        ['forms', 'kind_group'],
        ['changes', 'shape'],
    ] as const)
        expect(texts(area, 'bn')[key]).toMatch(/^[^দ]*গ্রুপ/);
    // The button that rejects a record stands beside the one that cancels, which is বাতিল.
    for (const area of areas()) {
        const [en, bn] = [texts(area, 'en'), texts(area, 'bn')];
        for (const key of Object.keys(en).filter((k) => /\breject/i.test(en[k]!)))
            expect(bn[key], `${area}.${key}`).toMatch(/^(?!.*বাতিল).*প্রত্যাখ্যা/);
        // So does the one that undoes changes, and whoever mixes them up loses what they wrote.
        for (const key of Object.keys(en).filter((k) => /^undo\b/i.test(en[k]!)))
            expect(bn[key], `${area}.${key}`).not.toContain('বাতিল');
    }
});

test('Bangla speaks politely of people, also of nobody', () => {
    const rude =
        /(কেউ|সবাই|মানুষ|অন্যরাও?) (?:[^ ।,:]+ ){0,6}((পারে|পারবে|দেখে|দেখবে|পড়ে|পড়বে|দেয়|পায়|করে)(?= না| কি না|[।,:]|$)|[^ ।,:]*(ে|য়)নি(?![^ ।,:]))/;
    // What nobody has done yet: কেউ করেনি, কেউ দেয়নি.
    expect('বাইরের কেউ যাচাই করেনি।').toMatch(rude);
    expect('এখনো কেউ উত্তর দেয়নি').toMatch(rude);
    expect('এখনো কেউ উত্তর দেননি').not.toMatch(rude);
    const wrong = areas().flatMap((area) =>
        Object.entries(texts(area, 'bn'))
            .filter(([, text]) => rude.test(text))
            .map(([key, text]) => `${area}.${key}: ${text}`),
    );
    expect(wrong).toEqual([]);
});

test('Bangla wording counts as a draft until somebody approves that exact text', () => {
    expect(drafts().every((d) => typeof d.text === 'string')).toBe(true);
});
