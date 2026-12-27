// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Bytes, base64url } from './encoding';

export const randomBytes = (n: number): Bytes => crypto.getRandomValues(new Uint8Array(n));

/** A random UUID, version 4. */
export const uuid = (): string => crypto.randomUUID();

/** 128 random bits as text, used once. */
export const token = (): string => base64url(randomBytes(16));
