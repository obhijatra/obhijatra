// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { RecordOut } from '@/lib/api/types.gen';
import { d } from './words';

/** What a record is called; one that the form gives no name has the end of its own ID. */
export const recordTitle = (r: Pick<RecordOut, 'title' | 'instance'>): string =>
    r.title || d('untitled', { id: r.instance.slice(-6) });

/** A name for a file, without the marks that Windows, Android and others do not allow in one. */
export const fileName = (name: string, ending: string): string =>
    `${name
        .replace(/[\\/:*?"<>|\p{Cc}\s]+/gu, ' ')
        .trim()
        .slice(0, 100)}.${ending}`;

/** A question before a colon, where a question mark would be one mark too many. */
export const topic = (question: string): string => question.replace(/[\s?:]+$/, '');
