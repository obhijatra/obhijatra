// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/* Runs before the page is painted, so that a dark page never flashes white. It is a file of its own
   and not part of the page because the server's security policy refuses scripts inside pages. Keep it
   in step with theme.ts, which takes over once the page runs. */
(function () {
    var choice = {};
    try {
        choice = JSON.parse(localStorage.getItem('obhijatra.appearance') || '{}') || {};
    } catch {
        /* Storage is blocked or holds something else: follow the system. */
    }
    var dark = choice.scheme ? choice.scheme === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches;
    var high = choice.contrast
        ? choice.contrast === 'high'
        : matchMedia('(prefers-contrast: more)').matches && !matchMedia('(forced-colors: active)').matches;
    var root = document.documentElement;
    root.setAttribute('data-kds-scheme', (dark ? 'dark' : 'light') + (high ? '-hc' : ''));
    if ([115, 130, 160, 200].indexOf(choice.text) >= 0) root.style.fontSize = choice.text + '%';
    /* A page that shows nothing yet may say so now (index.html of the live sessions does). */
    setTimeout(function () {
        root.setAttribute('data-late', '');
    }, 5000);
})();
