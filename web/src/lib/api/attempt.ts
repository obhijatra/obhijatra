// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** crypto.randomUUID() is missing where the website is opened without https. */
function randomName(): string {
    const bytes = crypto.getRandomValues(new Uint8Array(16));
    const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
    return hex.replace(/^(.{8})(.{4})(.{4})(.{4})/, '$1-$2-$3-$4-');
}

/**
 * One thing that somebody wants done, for example that this message is sent. On a weak connection it can
 * be done while the answer gets lost, and the person presses again. So all requests for it have the same
 * name, and the server does nothing twice under one name: it answers as it did before, or with
 * `arrived_before` when something else is asked for now.
 *
 * It belongs to the page or the dialog on which somebody presses, and is gone with it: who opens the page
 * once more wants another thing.
 */
export class Attempt {
    private held: string | undefined;

    get name(): string {
        return (this.held ??= randomName());
    }

    /** It is done, or the person knows that it was. What comes next is another thing. */
    over(): void {
        this.held = undefined;
    }
}
