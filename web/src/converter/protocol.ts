// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { ConvertOptions, ConvertResult, LoadProgress, ReadResult, Workbook } from './types';
import type { WriteAnswer } from './runtime';

/** The folder of the converter's files on our server, and the size of every file in it. */
export interface Bundle {
    base: string;
    files: Record<string, number>;
}

export type Job =
    | { op: 'convertFile'; data: Uint8Array; options: ConvertOptions }
    | { op: 'convertModel'; workbook: Workbook; options: ConvertOptions }
    | { op: 'readFile'; data: Uint8Array; fileName?: string }
    | { op: 'writeFile'; workbook: Workbook };

export type Request = { id: number; bundle: Bundle } | { id: number; job: Job };

export type Failure = 'network' | 'browser' | 'memory' | 'depth' | 'crash';

export type Response =
    | { type: 'progress'; progress: LoadProgress }
    | { type: 'loaded'; id: number }
    | { type: 'done'; id: number; answer: ConvertResult | ReadResult | WriteAnswer; memory: number }
    | { type: 'failed'; id: number; failure: Failure; message: string };
