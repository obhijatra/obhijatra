# Working rules for Claude in this repository

Obhijatra (অভিযাত্রা) is an offline-first survey and data-collection app, Android first. The owner (GitHub user `GRU953`) is not a programmer. The approved build plan and the architecture decisions (ADR-18 for Android) live in the owner's private planning repository; read them before changing the architecture. Where this file and the plan differ, ask the owner.

## Reporting to the owner

- Write in plain UK English (UK spelling and dates, for example 16 December 2026). Give a plain-English summary first, then the evidence (run links, versions, timings).
- Define any technical term in one plain sentence. Say "I don't know" or mark a claim UNVERIFIED rather than guess. Cite sources with the date you read them.

## The laptop's SSD is failing: no local builds

- Never run Gradle, Android, Go or Flutter builds, emulators or dependency downloads on the laptop. Keep only small text files here. No large downloads and no full clones of big repositories (read them with `gh api` or raw files).
- Every build and test runs on GitHub Actions. Push small, frequent commits on a branch, then watch with `gh run watch` and read failures with `gh run view --log-failed`.
- Large files (APKs, logs, screenshots) go to `/mnt/hdd/obhijatra/`, never the SSD.

## Things Claude never does

1. **Never approves deployments or releases.** Only the owner does, with his own click in his own browser.
2. **Never removes or weakens a protection**: rulesets, required checks, the gates below, workflow permissions, action pins, environments, security settings. Claude may only add protections at set-up, and tells the owner each time.
3. **Never touches signing secrets** (never reads, sets, replaces or deletes the `release` or `feed` environment secrets) and never adds repository-level secrets.
4. Never prints tokens or secrets, and never commits keys, passwords, `.env` files or `google-services.json`.
5. Never puts Google or Firebase code in the app: no Google Play services, Firebase, ML Kit, Crashlytics, analytics or `com.google.android.material`. Firebase is used **only from CI for testing**, with made-up data.
6. Never copies GPL, AGPL or LGPL code, or code with no licence. Never opens KoboToolbox's AGPL repositories or SurveyCTO's documentation to copy from them.
7. Never puts the owner's legal name or personal email in public files. The copyright holder in public files is "Aninda Studio (GRU953)".
8. Never uses real personal data or a real organisation's forms, data or names; tests use invented data only. The one exception (owner's decision, 18 December 2026): the engine tests download two public forms from JavaRosa's own test files at commit `297297fe3c23` (`whova_form.xml`, the WHO verbal-autopsy form, and `child_vaccination_VOL_tool_v12.xml`), refuse any copy whose size or fingerprint differs, and never commit them.
9. On the test phone (Galaxy A03s over USB), never opens or changes accounts, settings or personal data; only Obhijatra's own test apps are installed or removed.

## Gates that must stay on

- **Google-free gate** (`android/build-logic`): the build fails if any compile, runtime, test or desugaring classpath of any project and build variant contains `com.google.android.gms`, `com.google.firebase`, `com.google.mlkit`, `com.google.android.material`, `com.google.android.play` or `com.google.android.datatransport`, or if the `google-services`, Crashlytics, `oss-licenses`, App Distribution or Performance Monitoring Gradle plugins are applied.
- **Supply-chain gates** (`android/build-logic`, Wave 1 step 2), on what Gradle actually resolved for every project and build variant, found by name; each fails with a named error and also fails if it cannot see a classpath it must see, if any build other than `build-logic` is included, or if another build supplies a library (`OBHIJATRA_GATE_COVERAGE`):
  - engine boundary (`OBHIJATRA_ENGINE_BOUNDARY`): only `:engine:javarosa` compiles against, asks for or excludes JavaRosa (ODK's Maven groups), and no other project writes an exclusion with no group; no `files()` or `fileTree()` dependency on any classpath the gates read, any configuration another project can consume, or any annotation-processor or Kotlin compiler classpath, declared there or on a configuration it extends, and no JVM or plain module publishes a prebuilt jar or AAR (`OBHIJATRA_FILE_DEPENDENCY`);
  - JavaRosa pin (`OBHIJATRA_JAVAROSA_PIN`): pinned with `strictly()`, and resolved to exactly that version everywhere, never by `force` or a resolution rule, never swapped for another library, and never dropped where the engine ships;
  - one Bouncy Castle (`OBHIJATRA_BOUNCY_CASTLE`): older names are moved to the `jdk18on` family, and any other Bouncy Castle artefact (or the old `bouncycastle` group) is refused;
  - seeded traps on a made-up build type (`tools/ci/gate_traps.sh`), for these gates, the forbidden-API gate and the manifest rules, must keep failing for their named reasons.
- **Forbidden-API gate** (`android/build-logic`, Wave 1 step 2c; IC-114, build plan 2.7): the compiled classes of every module and build variant may not use network, process-starting, code-loading, reflection or WebView APIs (the list is in `ForbiddenApi.kt`) unless `ForbiddenApiGrants.kt` grants that rule to that module's folder (no grants yet; `System.loadLibrary` only per named native library). It runs before every APK, app bundle and installation, in `check` and in `obhijatraGates` (`OBHIJATRA_FORBIDDEN_API`; `OBHIJATRA_GATE_COVERAGE` if a module or variant is not scanned).
- **Manifest rules** (`android/build-logic`, Wave 1 step 2c; IC-117, SE-02): every app build variant's merged manifest exports exactly the components listed for it in `docs/security/exported-components.md` (with their permissions and each intent filter's actions, categories and data); every activity sets `android:taskAffinity=""`; only the `debug` build type is debuggable, only with a test application ID (`.debug`, `.testlab`), and never through aapt2's `--debug-mode`; only `benchmark` may be profileable, and only with a `.benchmark` application ID; no `android:largeHeap`; no `android.permission.INTERNET` except in a module named in `ManifestRules.INTERNET_MODULES` (none yet); no element in another XML namespace (`OBHIJATRA_MANIFEST_RULES`). CI also checks that the forbidden-API and manifest-rules reports were written and passed, so a gate switched off cannot pass silently.
- **Licence gate** (`tools/licencegate`, rules in `licensing/policy.yaml` and `licensing/exceptions.yaml`): allows MIT, BSD, Apache-2.0, ISC and the other listed permissive licences; MPL needs the owner's approval; GPL, AGPL, LGPL, SSPL, BUSL, FSL, noncommercial and unlicensed code are refused. Its seeded traps must keep failing.
- **APK checks** (`tools/apkcheck`): 16 KB page alignment of every native library, the size budget (25 MB or less per ABI), no `android:largeHeap` in the manifest (ADR-18 D20), no `android:debuggable` except in the debug test APK (checked with `--allow-debuggable`) and no `<profileable>` element (SE-02), with seeded traps on the real manifests.
- **Workflow rules** (`tools/ci/check_workflows.py`): every third-party action pinned to a full commit ID; least-privilege `permissions`; no `pull_request_target`, `workflow_run` or `issue_comment` triggers; no `${{ }}` inside `run:` scripts; no secrets.
- Weakening any of these, or changing `licensing/policy.yaml`, needs the owner's written yes.

## How changes reach `main`

- Only through pull requests; `main` is protected by a ruleset (pull request and passing checks required; no force-push or deletion).
- Claude may merge its own ordinary pull requests once every check is green.
- A pull request that touches a **protected path** (listed in `.github/CODEOWNERS`) is merged only after the owner's written yes to a plain-English summary of what changed, why, what could go wrong and which tests prove it.
- Commits use the existing Git identity (`Aninda`, GitHub no-reply address) and end with the attribution line given for the session.
- Merges made on GitHub (`gh pr merge`) do NOT use that identity: GitHub stamps them with the merging account's profile name and e-mail. On 16 December 2026 this put the owner's private details on 4 public commits. On 17 December 2026 the owner hid his public e-mail and chose to keep his GitHub profile name public on merges, but a private test merge still carried a personal e-mail address. So squash-merge only, always with the author e-mail set explicitly: `gh pr merge <n> --squash --author-email 225374119+GRU953@users.noreply.github.com` (never GitHub's Merge, "Update branch" or "Resolve conflicts" buttons, and never a rebase merge, which stamps the merging account as committer). After every merge, check the newest commit's author and committer with `gh api repos/obhijatra/obhijatra/commits --jq '.[0].commit|[.author,.committer]'`: the author e-mail must be the no-reply address and the committer `GitHub <noreply@github.com>`; stop if not.

## Technical facts

- App ID `io.github.obhijatra.app` (debug builds: `io.github.obhijatra.app.debug`, named "Obhijatra TEST"). Kotlin package root `io.github.obhijatra.app`. Kotlin class names avoid the product name.
- Android 10+ (minSdk 29); compile and target SDK 37; ABIs `arm64-v8a` and `armeabi-v7a`; Java 17 bytecode, JDK 21 in CI.
- Only builds with a suffixed application ID (`.debug`, `.benchmark`, `.testlab`) and the name "Obhijatra TEST" may be sent to Firebase Test Lab; the production ID never is.
- New Bangla wording is a draft until the owner or his named reviewer approves it; mark it so.
- Paused platforms (browser app, iPhone) get no folders until they resume.
