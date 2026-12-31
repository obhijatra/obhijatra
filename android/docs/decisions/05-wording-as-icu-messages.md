<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 05. The wording stays ICU messages on the phone

26 December 2026

**Decision.** `core/strings/tools/generate.py` writes the files in [`strings/`](../../../strings) as Android string resources without changing the messages. The app fills in values with Android's own `android.icu.text.MessageFormat`.

**Why.** The website uses the same messages. Android's `<plurals>` cannot hold a message with two numbers or a special text for zero, and turning messages into them by script would change what translators approved. Android has carried the ICU library since version 7, with Bangla plurals and digits.

**Turned down.** Conversion to `<plurals>` and `%1$s`; a formatter of our own.
