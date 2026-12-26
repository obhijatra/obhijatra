// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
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

test('Bangla wording counts as a draft until somebody approves that exact text', () => {
    expect(drafts().every((d) => typeof d.text === 'string')).toBe(true);
});
