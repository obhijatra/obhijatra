// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Finds codes in what a camera sees or in a photo. */
export interface Detector {
    detect(source: CanvasImageSource | Blob | ImageData): Promise<readonly { readonly rawValue: string }[]>;
}

interface NativeDetector {
    new (options: { formats: string[] }): Detector;
    getSupportedFormats(): Promise<string[]>;
}

/** The kinds ODK Collect reads, as far as each detector knows them. */
const WANTED = [
    'qr_code',
    'aztec',
    'data_matrix',
    'pdf417',
    'code_128',
    'code_39',
    'code_93',
    'codabar',
    'ean_13',
    'ean_8',
    'itf',
    'upc_a',
    'upc_e',
];

let detector: Promise<Detector> | undefined;

/** Phones often have a detector of their own; the library (1 MB) is fetched only where there is none. */
async function find(): Promise<Detector> {
    const Native = (globalThis as { BarcodeDetector?: NativeDetector }).BarcodeDetector;
    const formats = (await Native?.getSupportedFormats().catch(() => null)) ?? [];
    // Some browsers have the name but no detector behind it.
    if (Native && formats.includes('qr_code') && formats.includes('code_128')) {
        return new Native({ formats: WANTED.filter((f) => formats.includes(f)) });
    }
    const { libraryDetector } = await import('./barcodes.js');
    return await libraryDetector(WANTED);
}

export function codeDetector(): Promise<Detector> {
    detector ??= find().catch((e: unknown) => {
        detector = undefined;
        throw e;
    });
    return detector;
}
