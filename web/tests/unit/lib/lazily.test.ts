// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { createSSRApp, h } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { again, lazily } from '@/lib/lazily';

/** Comes only after it has been asked for so many times. */
const late = <T>(times: number, what: T) => {
    const asked = { times: 0 };
    const fetch = async () => {
        if (++asked.times < times) throw new Error(`lost ${asked.times}`);
        return what;
    };
    return { asked, fetch };
};

test('a part of the app that does not come is asked for again', async () => {
    const { asked, fetch } = late(3, 'here');
    expect(await again(fetch)).toBe('here');
    expect(asked.times).toBe(3);
});

test('what never comes ends with the reason', async () => {
    const { asked, fetch } = late(9, 'here');
    await expect(again(fetch)).rejects.toThrow('lost 3');
    expect(asked.times).toBe(3);
});

test('the place on the screen is filled although the first request was lost', async () => {
    const part = lazily(late(2, { render: () => h('p', 'The record') }).fetch);
    expect(await renderToString(createSSRApp(part))).toBe('<p>The record</p>');
});
