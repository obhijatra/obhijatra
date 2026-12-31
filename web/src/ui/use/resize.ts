// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * Calls `then` when one of the elements has got another size, and once for the size they have now. That
 * happens just before the next picture is drawn and not right away: what `then` changes can give an
 * element yet another size, which browsers report as an error while they still tell about sizes.
 */
export function onResize(
    elements: Iterable<Element>,
    then: (sizes: readonly ResizeObserverEntry[]) => void,
): () => void {
    let frame = 0;
    const observer = new ResizeObserver((sizes) => {
        cancelAnimationFrame(frame);
        frame = requestAnimationFrame(() => then(sizes));
    });
    for (const el of elements) observer.observe(el);
    return () => {
        observer.disconnect();
        cancelAnimationFrame(frame);
    };
}
