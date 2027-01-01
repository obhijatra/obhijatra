<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# The Android app

A native app in Kotlin and Compose for Android 10 and newer. It joins an organisation's server, keeps a person's forms and answers encrypted on the phone, works without a connection, and sends finished records when the connection is good enough. The rules it shares with the server and the web app are in [`contracts/`](../contracts); why it is built this way is in [`docs/decisions/`](docs/decisions).

There is no release to install yet, and nobody has used the app on a real phone. What works, what proves it and what is still missing is in [`docs/progress.md`](../docs/progress.md).

## Parts

| Module               | What it does                                                                                        | Runs without a phone |
| -------------------- | --------------------------------------------------------------------------------------------------- | -------------------- |
| `core/text`          | The one form in which text is kept, compared, put in order and searched                             | yes                  |
| `core/crypto`        | Strict JSON, signed messages, sealed packages, the PIN, encrypted boxes                             | yes                  |
| `core/network`       | HTTPS                                                                                               | yes                  |
| `engine/api`         | What the app knows about forms: screens, questions, answers, mistakes                               | yes                  |
| `engine/javarosa`    | The same with JavaRosa behind it. Nothing else may use JavaRosa ([list](../ENGINE-TOUCHPOINTS.md))  | yes                  |
| `sync/device`        | One person's store, joining, pulling, packing, sending, corrections, orders from the office         | yes                  |
| `sync/android`       | SQLCipher, Android's key store and the state of the network, for `sync/device`                      | no                   |
| `core/strings`       | The wording from [`strings/`](../strings) as Android resources; numbers, dates, the app's language  | with Robolectric     |
| `core/designsystem`  | Colours, type, icons and the parts that every screen is built from                                  | with Robolectric     |
| `capture`            | Scanning codes, taking photos, choosing files, finding the position                                 | partly               |
| `feature/enrol`      | Language, joining a server, choosing a PIN, unlocking                                               | with Robolectric     |
| `feature/formentry`  | Filling in a form                                                                                   | with Robolectric     |
| `feature/work`       | Forms, drafts, records on their way, corrections, messages, settings                                | with Robolectric     |
| `app`                | Puts the parts together: the one activity, moving between screens, work in the background           | with Robolectric     |

Whatever protects or moves data is plain Kotlin behind four small interfaces (`sync/device/…/phone`): the database, the key store, HTTPS and the network. That is why it can be tested on any computer, with a clock that tests turn and a server that breaks on purpose.

## Building and testing

GitHub Actions builds and tests everything on every pull request (`.github/workflows/pr.yml`), and runs the app on an emulator (`.github/workflows/android-emulator.yml`). On a computer with JDK 21 and the Android SDK:

```bash
./gradlew :app:assembleDebug                      # the test app, "Obhijatra TEST"
./gradlew testDebugUnitTest test                  # all tests that need no phone, and those of the release
./gradlew obhijatraGates                          # the checks on libraries, forbidden calls and permissions
python3 core/strings/tools/generate.py            # after changing strings/
```

`-Pobhijatra.emulator=true` adds the processor type of a PC's emulator. Such an app is only for tests.

R8 shrinks and renames the app that people get, and what the app looks up by a name may be lost on the way. So there is a third build besides `debug` and `release`: `shrunk` is the release under the ID and the name of a test app. `android/tools/first_path.sh` tries either of the two on an emulator:

```bash
./gradlew -Pobhijatra.emulator=true -Pobhijatra.test.build=shrunk :app:assembleShrunk :app:assembleShrunkAndroidTest
OBHIJATRA_BIN=<the server program> tools/first_path.sh shrunk
```

Some tests need the real server (`OBHIJATRA_BIN`), the published examples (`OBHIJATRA_CONTRACTS`) or the form tests that both apps share (`OBHIJATRA_CONFORMANCE`), and are skipped without them. The run on the emulator gives them all three and fails if one of them is skipped; `python3 ../tools/ci/skipped_tests.py .` names those that were.

Screenshots of the screens are written to `build/outputs/roborazzi/` of each module by its tests.
