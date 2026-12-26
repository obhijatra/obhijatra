// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Detector } from './detector';

/** The library that reads codes, with its own 1 MB of WebAssembly from our server. */
export function libraryDetector(formats: readonly string[]): Promise<Detector>;
