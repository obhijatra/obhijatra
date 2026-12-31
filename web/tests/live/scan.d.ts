// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** What the QR codes in a picture say, as the camera of a phone reads them. */
export function scan(picture: Uint8Array): Promise<string[]>;
