<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0003 Vue 3, TypeScript and Vite for everything in the browser

26 December 2026. Accepted.

**Decision.** One Vite project with separate entries for the console, collection app, public form and live sessions. Vue 3 with TypeScript in strict mode. Our own components, styled from `design-tokens/`; no component library with a look of its own. State in small composables; no global state library. Vitest for units, Playwright for end-to-end tests in Chromium, WebKit and Firefox.

**Why.** Vue is small, fast on weak phones, stable (long support record) and is what ODK's own web client uses with this engine, so the pairing is proven. Separate entries keep the phone download small.

**Budgets, checked in CI.** Collection app first load, compressed: 600 KB with the form engine, 150 KB without. Live participant page: 90 KB. The figures for every page are in `web/size-budgets.json`.

**Turned down.**
- *React:* larger runtime, and an adapter between it and the engine's reactive state that nobody else maintains.
- *Solid:* smallest and native to the engine, but a much smaller community for a product meant to last.
- *Material or other ready-made component sets:* heavy, and make the product look like everyone else's.
