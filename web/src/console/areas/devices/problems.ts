// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { DeviceOut } from '@/lib/api/types.gen';
import { formatBytes, formatDate, formatRelative } from '@/lib/i18n';
import { d } from './words';

const DAY = 86_400_000;

/** The problems of a device in words. A newer server may know some that this page does not. */
export const problemsOf = (x: DeviceOut): string[] => x.problems.filter((p) => d.has(`problem_${p}`));

export const problemText = (problem: string): string => {
    const key = `problem_${problem}`;
    return d.has(key) ? d(key) : problem;
};

/** What to do about a problem, with the numbers that belong to it. */
export function adviceFor(problem: string, x: DeviceOut): string {
    const name = x.person_name;
    if (problem === 'clock_wrong') {
        const time = d('days', { n: Math.round(Math.abs(x.clock_skew) / DAY) });
        return d(x.clock_skew > 0 ? 'fix_clock_ahead' : 'fix_clock_behind', { name, time });
    }
    const key = `fix_${problem}`;
    if (!d.has(key)) return '';
    return d(key, {
        name,
        n:
            { unsent_long: x.report.unsent, records_missing: x.chain_gaps, records_refused: x.refused }[
                problem
            ] ?? 0,
        when:
            problem === 'unsent_long'
                ? formatDate(x.report.oldest_unsent)
                : formatRelative(x.last_seen_at || x.enrolled_at),
        size: formatBytes(x.report.free_bytes),
        app: x.app,
    });
}
