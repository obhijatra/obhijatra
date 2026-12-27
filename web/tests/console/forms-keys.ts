// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { fingerprintOf } from '../../src/lib/fingerprint';

/** A key as another program would make it, to compare the website's with. */
export async function makeKey() {
    const secret = await generateHybridIdentity();
    const recipient = await identityToRecipient(secret);
    return { secret, recipient, fingerprint: await fingerprintOf(recipient) };
}
