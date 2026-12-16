# Obhijatra (অভিযাত্রা)

Obhijatra is a survey and data-collection app that is being built to work **offline first**: people fill in forms on an Android phone with no internet, and the answers are sent to their organisation's own server when a stable connection is available. It takes its ideas from ODK, KoboToolbox, SurveyCTO and Slido.

## Status: pre-alpha, not ready for use

- **Nothing here is usable yet.** The app is an empty screen while the building blocks (automatic builds, checks and phone tests) are set up.
- **Not yet independently audited.** No outside security review has been done. Do not use any build from this repository for real or personal data.
- **Android first.** The first version is a native Android app for Android 10 and newer, designed to run well on low-cost phones such as the Samsung Galaxy A03s. A browser version and an iPhone app may follow later, one platform at a time.

## Licence

Obhijatra's source code is public, but it is **not open source**. It is licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE.md):

- Free for personal and other noncommercial use, and for charities, schools, public research bodies and government bodies, as that licence describes.
- Businesses and other commercial users will need a separate paid licence. **No commercial licence is on sale yet**; it will be offered only after its terms have been checked by a lawyer.

Copyright 2026 Aninda Studio (GRU953).

## An earlier, separate project

An earlier Obhijatra project with a different design (Flutter and Go) lives at [obhijatra/obhijatra-flutter-2026](https://github.com/obhijatra/obhijatra-flutter-2026) under the AGPL-3.0 licence. It is a separate codebase. This repository was started afresh on 16 December 2026; the few documents and settings adapted from the owner's earlier projects are listed in [PROVENANCE.csv](PROVENANCE.csv).

## How it is built

- Every build and test runs on GitHub Actions (GitHub's free build machines for public repositories). Nothing is published from a personal computer.
- Automated tests on real phones use Firebase Test Lab (a Google service that runs apps on phones in its data centres) with made-up data only. The app itself contains **no Google or Firebase code**, and a check fails the build if any appears.
- A licence check fails the build if a library under a licence we cannot use (for example GPL or AGPL) is added.

## Repository layout

| Folder | What it holds |
|---|---|
| `android/` | The Android app (Kotlin and Jetpack Compose), built with Gradle |
| `licensing/` | The licence-check rules |
| `tools/` | Small checking scripts used by the automatic builds |
| `docs/` | Guides and results notes |
| `register/`, `server/`, `converter/`, `contracts/`, `conformance/`, `design-tokens/`, `strings/`, `spikes/` | `register/` holds the platform register ("what works where": one row per feature with its Android status); the others are placeholders for later steps. Each has a short README |

## Reporting problems

- **Security problems:** please report them privately, as described in [SECURITY.md](SECURITY.md).
- **Other problems and ideas:** open an issue. Please never include real personal data.
- **Code contributions** are not accepted yet; [CONTRIBUTING.md](CONTRIBUTING.md) explains why.
