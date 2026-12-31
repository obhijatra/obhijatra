// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { beforeAll, expect, test } from 'vitest';
import { ended, onServerClock, pathOf, reason, REASONS, zoneHere } from '@/console/areas/server/backups';
import { programsOf, sectionsOf } from '@/console/areas/server/licences';
import { s } from '@/console/areas/server/words';
import type { BackupsOut } from '@/lib/api/types.gen';
import { closeSnack, snack } from '@/ui/snackbar';

beforeAll(() => s.load());

test('The licence texts of the server are taken apart by name, and nothing of them is lost', () => {
    const file = readFileSync('../server/internal/licences/licences.txt', 'utf8');
    const all = sectionsOf(file);
    expect(all.length).toBeGreaterThan(10);
    expect(all.map((l) => l.name).join('\n')).toContain('Go and its standard library');
    for (const { name, text } of all) {
        expect(name).not.toBe('');
        expect(text.length, name).toBeGreaterThan(100);
    }
    const letters = (of: string) => of.replace(/[\s=]/g, '').length;
    const introduction = file.slice(0, file.indexOf('='.repeat(80)));
    expect(letters(introduction) + letters(all.map((l) => l.name + l.text).join(''))).toBe(letters(file));
});

test('So are those of the converter', () => {
    const line = `\n${'-'.repeat(80)}\n\n`;
    const all = programsOf(
        ['About it.\n', 'one 1.0 (MIT), compiled from the published files.\nTerms\n', 'two 2 (MIT)\n'].join(
            line,
        ),
    );
    expect(all.map((l) => l.name)).toEqual(['one 1.0 (MIT)', 'two 2 (MIT)']);
    expect(all[0]!.text).toMatch(/^one 1\.0 .*Terms$/s);
});

test('A file without names in it has no sections', () => {
    expect(sectionsOf('')).toEqual([]);
    expect(sectionsOf('Only words')).toEqual([]);
});

test('Where a backup is, is written as the system of the server writes it', () => {
    expect(pathOf('/var/lib/obhijatra/backups', 'a.zip')).toBe('/var/lib/obhijatra/backups/a.zip');
    expect(pathOf('C:\\ProgramData\\Obhijatra\\backups', 'a.zip')).toBe(
        'C:\\ProgramData\\Obhijatra\\backups\\a.zip',
    );
});

test('A time is told as the clock of the server shows it', () => {
    const when = Date.UTC(2026, 11, 26, 20);
    for (const [zone, wall] of [
        ['+00:00', '20:00'],
        ['+06:00', '02:00'],
        ['+05:30', '01:30'],
        ['-03:30', '16:30'],
    ] as const) {
        const there = new Date(onServerClock(when, zone));
        const read = [there.getHours(), there.getMinutes()].map((n) => String(n).padStart(2, '0')).join(':');
        expect(read, zone).toBe(wall);
    }
});

test('The zone of this computer is written as the server writes one', () => {
    const when = Date.UTC(2026, 11, 26, 20);
    const zone = zoneHere(when);
    expect(zone).toMatch(/^[+-]\d\d:\d\d$/);
    expect(onServerClock(when, zone)).toBe(when);
});

test('How a backup ended is said only when it is known', () => {
    const at = (when: number, failed = '') => ({ good: when ? { at: when } : null, failed }) as BackupsOut;
    for (const [before, now, says] of [
        [at(0), at(1), s('make_done')],
        [at(1), at(2), s('make_done')],
        [at(1), at(1), s('make_broken')],
        [at(1), at(1, 'room'), undefined],
        // The page was opened before the last good one. The one after it failed, which stands on the page.
        [at(1), at(2, 'room'), undefined],
    ] as const) {
        closeSnack();
        ended(before, now);
        expect(snack.value?.text).toBe(says);
    }
});

test('A reason that this website does not know yet still gets words', () => {
    expect(reason('room')).not.toBe(reason('folder'));
    expect(reason('something-new')).toBe(reason('another'));
    expect(new Set([...REASONS, 'other'].map(reason)).size).toBe(REASONS.length + 1);
});
