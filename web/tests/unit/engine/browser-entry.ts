// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Everything the tests may use within the browser. */

import * as vue from 'vue';
import * as engine from '@/engine';
import { choosesFrom } from '@/engine/chooses';
import { refusal, runCase } from './harness';

const tools = { vue, engine, choosesFrom, runCase, refusal };
export type BrowserTools = typeof tools;

declare global {
    // oxlint-disable-next-line no-var
    var tools: BrowserTools;
    /** Puts the clock of the page to this time, where it stands still. */
    // oxlint-disable-next-line no-var
    var setClock: (now: string) => Promise<void>;
}
globalThis.tools = tools;
