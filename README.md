# Obhijatra (অভিযাত্রা)

Obhijatra is a survey and data-collection app that is being built to work **offline first**: people fill in forms on a phone or in a browser with no internet, and the answers are sent to their organisation's own server when a stable connection is available. It takes its ideas from ODK, KoboToolbox, SurveyCTO and Slido.

## Status: pre-alpha, not ready for use

- **Nothing here is ready for use yet.** In tests, a form now goes the whole way: from a spreadsheet to a browser that works without internet, back to the server as a record, and onto the website where the organisation checks, corrects and exports it. The Android app goes the same way on virtual phones: it joins a server, fills in forms, sends the records and corrects what the office sends back. It has not been tried on a real phone, and there is no release of it to install. Live polls, quizzes and audience questions work in tests too. Public forms do not exist yet. What works, and what does not, is in [docs/progress.md](docs/progress.md) and [tracker/](tracker/).
- **Not yet independently audited.** No outside security review has been done. Do not use any build from this repository for real or personal data.
- **Three platforms are planned.** A native Android app for Android 10 and newer, designed for low-cost phones such as the Samsung Galaxy A03s; a web app that works offline and is meant to be installed on an iPhone from Safari; and a server with an admin website that an organisation runs itself. How they fit together: [docs/architecture.md](docs/architecture.md). Known limits: [docs/security/limits.md](docs/security/limits.md).

## Licence

Obhijatra's source code is public, but it is **not open source**. It is licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE.md):

- Free for personal and other noncommercial use, and for charities, schools, public research bodies and government bodies, as that licence describes.
- Businesses and other commercial users will need a separate paid licence. **No commercial licence is on sale yet**; it will be offered only after its terms have been checked by a lawyer.

Copyright 2026 Aninda Studio (GRU953).

## An earlier, separate project

An earlier Obhijatra project with a different design (Flutter and Go) lives at [obhijatra/obhijatra-flutter-2026](https://github.com/obhijatra/obhijatra-flutter-2026) under the AGPL-3.0 licence. It is a separate codebase. This repository was started afresh on 16 December 2026; the few documents and settings adapted from the owner's earlier projects are listed in [PROVENANCE.csv](PROVENANCE.csv).

## How it is built

- Every build and test runs on GitHub Actions (GitHub's free build machines for public repositories). Nothing is published from a personal computer.
- Every change to the website is tried in Chromium, Firefox and WebKit (the browser engine of Safari) against the real server program.
- Automated tests on real phones use Firebase Test Lab (a Google service that runs apps on phones in its data centres) with made-up data only. The app itself contains **no Google or Firebase code**, and a check fails the build if any appears.
- A licence check fails the build if a library under a licence we cannot use (for example GPL or AGPL) is added. Licence texts of work by others that does not bring its own are in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).

## Repository layout

| Folder | What it holds |
|---|---|
| `android/` | The Android app (Kotlin and Jetpack Compose), built with Gradle |
| `server/` | The server (Go) and its admin API |
| `web/` | The admin website, the web collection app and live sessions; later public forms (TypeScript and Vue) |
| `converter/` | Turns a spreadsheet form (XLSForm) into a form, inside the browser |
| `strings/` | The wording in English and Bangla (the Bangla is a draft) |
| `conformance/` | Test forms, and what must happen when they are filled in, the same on every platform |
| `contracts/` | The exact formats between phones, browsers and servers, with test vectors |
| `tracker/` | Every feature and whether it passes on each platform |
| `licensing/` | The licence-check rules |
| `tools/` | Small checking scripts used by the automatic builds |
| `docs/` | Guides and results notes |
| `register/`, `design-tokens/` | The feature register; colours and sizes. Each has a short README |
| `spikes/` | A place for early experiments, empty so far |

## Reporting problems

- **Security problems:** please report them privately, as described in [SECURITY.md](SECURITY.md).
- **Other problems and ideas:** open an issue. Please never include real personal data.
- **Code contributions** are not accepted yet; [CONTRIBUTING.md](CONTRIBUTING.md) explains why.
