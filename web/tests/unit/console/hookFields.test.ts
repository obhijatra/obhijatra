// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeAll, expect, test, vi } from 'vitest';
import { freshHook } from '@/console/areas/programs/hook';
import HookFields from '@/console/areas/programs/HookFields.vue';
import { o } from '@/console/areas/programs/words';
import { common, startStrings } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { mount } from '../../ui/mount';

beforeAll(() => startStrings([common, errors, o]));
afterEach(() => vi.unstubAllGlobals());

const field = (path: string, kind: string, label: string, more = {}) => ({
    path,
    kind,
    type: 'string',
    label: { en: label },
    ...more,
});

test('only what the form has no more is called a thing of older versions', async () => {
    const schema = {
        languages: ['en'],
        fields: [
            field('visit', 'group', 'The visit'),
            field('visit/owner', 'value', 'Who owns it?', { control: 'input', read_only: true }),
            field('visit/depth', 'value', 'How deep is it?', { control: 'input' }),
            field('member', 'repeat', 'People of the house'),
        ],
    };
    vi.stubGlobal(
        'fetch',
        vi.fn(async () => Response.json({ schema })),
    );
    const page = mount(HookFields, {
        errors: {},
        forms: [{ id: 'f', version_id: 'v', name: 'Wells' }],
        answers: true,
        modelValue: {
            ...freshHook(),
            form: 'f',
            answers: 'chosen',
            fields: ['visit', 'visit/owner', 'member', 'gone'],
        },
    });
    const labels = () => page.all('label').map((x) => x.textContent!.trim());
    await vi.waitFor(() => expect(labels()).toContain('How deep is it?'));
    expect(labels()).toEqual(
        expect.arrayContaining([
            'The visit',
            'Who owns it?',
            'People of the house',
            o('hook_field_old', { name: 'gone' }),
        ]),
    );
    expect(labels().filter((x) => x.includes('older versions'))).toHaveLength(1);
    page.done();
});
