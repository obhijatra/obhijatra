// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Everything the tests may use within the browser. */

import * as vue from 'vue';
import * as engine from '@/engine';
import { refusal, runCase } from './harness';

const tools = { vue, engine, runCase, refusal };
export type BrowserTools = typeof tools;

declare global {
    // oxlint-disable-next-line no-var
    var tools: BrowserTools;
}
globalThis.tools = tools;
