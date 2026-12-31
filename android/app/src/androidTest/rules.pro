# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# For the tests of the shrunk app, which R8 puts into an APK of their own and leaves whole.

# The made-up office brings a database for a computer, which stays out of the phone (app/build.gradle.kts).
-dontwarn org.sqlite.**
