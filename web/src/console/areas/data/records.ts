// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { address, call, send } from '@/lib/api/client';
import type {
    RecordDetail,
    RecordPage,
    RecordPoints,
    RecordPointsIn,
    RecordQueryIn,
    RecordRevisionData,
    RecordSummary,
    RecordSummaryIn,
} from '@/lib/api/types.gen';

/**
 * Where the records of a form come from: the server, or the memory of this browser once an
 * end-to-end encrypted form has been opened here. Every page works with either.
 */
export interface Records {
    page(query: RecordQueryIn, signal?: AbortSignal): Promise<RecordPage>;
    points(query: RecordPointsIn, signal?: AbortSignal): Promise<RecordPoints>;
    summary(query: RecordSummaryIn, signal?: AbortSignal): Promise<RecordSummary>;
    record(id: string, signal?: AbortSignal): Promise<RecordDetail>;
    revision(id: string, revision: number, signal?: AbortSignal): Promise<RecordRevisionData>;
    /** The record as the form wrote it. */
    xml(id: string, revision?: number): Promise<string>;
    file(id: string, name: string, revision?: number): Promise<Blob>;
    /** An address for <img> and for saving. Null where the file has to be opened first; see file(). */
    fileAddress(id: string, name: string, revision?: number): string | null;
}

const of = (id: string) => ({ submission: id });

export const xmlAddress = (id: string, revision?: number) =>
    address('GET /api/v1/submissions/{submission}/xml', { path: of(id), query: { revision } });

export const fileAddress = (id: string, name: string, revision?: number) =>
    address('GET /api/v1/submissions/{submission}/files/{name}', {
        path: { ...of(id), name },
        query: { revision },
    });

export function onServer(form: string): Records {
    const path = { form };
    const with_ = (signal?: AbortSignal) => (signal ? { signal } : {});
    return {
        page: (body, signal) =>
            call('POST /api/v1/forms/{form}/submissions/query', { path, body, ...with_(signal) }),
        points: (body, signal) =>
            call('POST /api/v1/forms/{form}/submissions/points', { path, body, ...with_(signal) }),
        summary: (body, signal) =>
            call('POST /api/v1/forms/{form}/submissions/summary', { path, body, ...with_(signal) }),
        record: (id, signal) =>
            call('GET /api/v1/submissions/{submission}', { path: of(id), ...with_(signal) }),
        revision: (id, revision, signal) =>
            call('GET /api/v1/submissions/{submission}/revisions/{revision}', {
                path: { ...of(id), revision: String(revision) },
                ...with_(signal),
            }),
        xml: async (id, revision) => (await send('GET', xmlAddress(id, revision))).text(),
        file: async (id, name, revision) => (await send('GET', fileAddress(id, name, revision))).blob(),
        fileAddress,
    };
}
