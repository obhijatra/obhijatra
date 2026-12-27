<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0002 One form format, two ODK engines, shared tests

26 December 2026. Accepted.

**Decision.** The XForm produced by pyxform is the contract. JavaRosa runs it on Android and `@getodk/xforms-engine` runs it in browsers, both unmodified except for a small, listed set of patches in the browser engine that add functions JavaRosa users expect, make them reckon as JavaRosa does, or keep an answer whose choice has left its list (`web/src/engine/library.ts`, listed in `conformance/differences.md`). `conformance/` holds forms with the expected result of each step; both engines must give the same answers.

**Why.** Both engines are Apache-2.0, kept up by ODK, and follow the ODK XForms specification. Forms people already have keep working. Writing an engine is years of work and the most dangerous place to be subtly wrong.

**Turned down.**
- *JavaRosa compiled to JavaScript or WebAssembly:* large download and an unsupported path.
- *Enketo in the browser:* HTML transformation needs a server step and jQuery-era widgets.
- *Our own engine:* see above.

**Consequences.** A difference between the engines is a defect with a test, recorded in `conformance/differences.md` until fixed. Features the engine lacks (drafts, entities offline, audit log, media capture, bar codes) are built around it, not inside it.
