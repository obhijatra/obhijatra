<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 06. The build refuses calls and permissions that nobody has reviewed

31 December 2026

**Decision.** Two checks in [`build-logic`](../../build-logic) read what the build has made, for every build variant, before anything can be packed or installed.

- **Forbidden calls** (`OBHIJATRA_FORBIDDEN_API`). Our own compiled classes may not speak to a network, start programs, load code, call by reflection or show web pages ([`ApiBans.kt`](../../build-logic/src/main/kotlin/io/github/obhijatra/buildlogic/ApiBans.kt)), except where [`ForbiddenApiGrants.kt`](../../build-logic/src/main/kotlin/io/github/obhijatra/buildlogic/ForbiddenApiGrants.kt) allows one source file, or the module `core/network`, one API, and says why.
- **The merged manifest** (`OBHIJATRA_MANIFEST_RULES`). Permissions and the parts that other apps can open are exactly those in two reviewed tables, [`permissions.md`](../../../docs/security/permissions.md) and [`exported-components.md`](../../../docs/security/exported-components.md), not one more or less. The settings that keep answers out of Android's backups and require encryption on the way have exactly the values in [`ManifestRules.kt`](../../build-logic/src/main/kotlin/io/github/obhijatra/buildlogic/ManifestRules.kt).

**Why.** The app promises to speak to one server only and to ask the phone for little. A new version of a library can add a permission or an open part without a word, and a call to another server is easy to miss in a review of many files. Both are hard to see in the source and easy to see in what comes out of the compiler and of the merge. A list that must match in both directions also never says more than is true.

**How it is kept simple.**

- An allowance is for one file, because that is what a person reviews. One that nothing uses any more fails the build. Only a library that is not part of Java or Android can be allowed as a whole, as OkHttp in `core/network`.
- A module with an allowance may compile only what lies in its own folder. Otherwise code from anywhere could use it, out of sight of who reviews the module. The name of an allowed file may be there only once: a compiled class tells the name of its source file, not where that is.
- A native library is allowed by its name. If only the running app knows the name, nothing allows it.
- The tables are compared letter by letter with what the check prints, so the message of a failure can be copied into them.
- Code for tests is not read, and neither are test fixtures, which several modules share for their tests: they open sockets to made-up servers, start the real one and look into Android by reflection, and would need more allowances than the app itself. Instead, the build stops if test fixtures are in what goes to people.

**What it does not see.** The code of libraries, except through the permissions and parts they bring; native code; what the app asks other apps or Android to do for it, such as opening a web page, printing or reading a text aloud; parts that are opened to other apps while the app runs; source folders that a task of the build writes, which lie in the build folder; lines of the manifest that no rule names, such as a library of the phone (`uses-library`). On one's own computer a check can be left out (`-x`): CI does not do that, and looks for the report of each. The rules read the manifest that goes into the app; the finished app is read again only for a large heap, `debuggable` and `profileable` (`tools/apkcheck`). What stands in the two files for backup and encryption, and that no kind of phone gets others, is checked by the app's `ManifestTest`.

**Turned down.**

- *Android's Lint or detekt with a list of forbidden imports.* They read source files, so they miss what the compiler adds and what a full name in the middle of a line does, and a comment in the source can switch them off.
- *Reading the finished app instead of our classes.* After R8 the names are gone, and the code of libraries, which do speak to networks, cannot be told from ours.
- *Allowing a kind of call for a whole module.* `sync/android` needs three small things of the network. With the whole kind it could also open a connection.
- *Only a list of forbidden permissions.* It would let through every one that nobody has thought of.
