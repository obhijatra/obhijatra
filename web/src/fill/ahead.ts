// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * Fetches now what is otherwise fetched when a question first needs it. A page that is not kept on the device as a
 * whole calls this once the form is open, so that a connection that breaks in the middle stops nobody. All of it
 * together is small; only the library that reads codes is large, and it comes only for a form that reads them.
 */
export async function fetchParts(xform: string): Promise<void> {
    await Promise.all([
        import('./controls/WhenControl.vue'),
        import('./controls/FileControl.vue'),
        import('./controls/TraceControl.vue'),
        import('./controls/RankControl.vue'),
        import('./controls/RangeControl.vue'),
        import('./controls/ConfirmControl.vue'),
        import('./controls/PlaceControl.vue'),
        import('./controls/CodeControl.vue'),
        import('./controls/PictureControl.vue'),
        import('./controls/SketchDialog.vue'),
        import('./controls/PhotoDialog.vue'),
        import('./controls/ImageMap.vue'),
        import('./controls/ChoiceMap.vue'),
        import('./controls/ScannerDialog.vue'),
        import('./parts/RepeatInline.vue'),
    ]);
    if (xform.includes('barcode')) await (await import('./controls/detector')).codeDetector();
}
