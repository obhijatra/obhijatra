// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** A QR code with this text, as a picture and as one byte for each square. */
export function codeOf(text: string): Promise<{
    readonly image: Blob | null;
    readonly symbol: { readonly data: Uint8ClampedArray; readonly width: number; readonly height: number };
}>;
