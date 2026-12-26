// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Plain JavaScript with types of our own beside it: the library's types declare a global "FS" that
// the spreadsheet converter's Pyodide declares differently, and a program can have only one.

import { BarcodeDetector, prepareZXingModule } from 'barcode-detector/ponyfill';
import wasm from 'zxing-wasm/reader/zxing_reader.wasm?url';

export async function libraryDetector(formats) {
    // Left to itself the library would fetch this file from a public server.
    await prepareZXingModule({ overrides: { locateFile: () => wasm }, fireImmediately: true });
    return new BarcodeDetector({ formats });
}
