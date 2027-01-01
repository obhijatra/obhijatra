// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readdirSync, readFileSync } from 'node:fs';
import { basename, join } from 'node:path';
import { expect, test } from 'vitest';

const folder = new URL('../../src/fill', import.meta.url).pathname;
const read = (file: string) => readFileSync(join(folder, file), 'utf8');
const late = (text: string) =>
    [...text.matchAll(/import\('(\.[^']+)'\)/g)].map(([, path]) => basename(path!));

// A page that fetches the parts of a form ahead has to know all of them: one that is missing would stop somebody
// whose connection breaks in the middle of the form.
test('every part that a question fetches later is in the list of what is fetched ahead', () => {
    const opening = ['OpenForm.vue', 'FormFiller.vue', 'RecordView.vue'];
    const files = readdirSync(folder, { recursive: true, encoding: 'utf8' }).filter(
        (f) => /\.(ts|vue)$/.test(f) && !['ahead.ts', join('controls', 'detector.ts')].includes(f),
    );
    const needed = files.flatMap((f) => late(read(f))).filter((f) => !opening.includes(f));
    expect(needed.length).toBeGreaterThan(10);
    expect(new Set(late(read('ahead.ts')).filter((f) => f !== 'detector'))).toEqual(new Set(needed));
});
