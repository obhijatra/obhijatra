# Device harness: scripts for the test phone

Scripts that put Obhijatra's **test builds** on the Galaxy A03s test phone over the USB cable and measure them (build plan section 4.1, "Device harness"). They run on the laptop the phone is plugged into (Linux, bash). Nothing is built on the laptop: the APK (the Android app file) comes from GitHub Actions.

## Safety rules built into the scripts

- **Only Obhijatra's test builds** are installed, measured or removed: app IDs `io.github.obhijatra.app.debug`, `.benchmark` and `.testlab`, named "Obhijatra TEST". Any other app ID is refused, including the real app ID `io.github.obhijatra.app`.
- **Nothing else on the phone is opened or changed**: no other app, account, setting or personal data. The scripts only wake the screen (the test phone has no screen lock), start and stop the test app, and read.
- **No serial number** is ever written into a saved file. The scripts read it only to remove it, and `session.sh` checks that none is left.
- **The log is filtered on the phone**: only the test app's own lines and the system's lines that name it reach the laptop.
- **Big files stay on the HDD** (`/mnt/hdd/obhijatra-builds/`). A folder on the failing system SSD, or an unmounted HDD, is refused.

## The scripts

| Script | What it does |
|---|---|
| `fetch-apk.sh [--run RUN_ID]` | Downloads the test APK from the newest passing "PR checks" run on `main` (or the given run), checks it against GitHub's published SHA-256 fingerprint, and saves it in `/mnt/hdd/obhijatra-builds/run-<run ID>/` with a `SOURCE.txt` saying where it came from |
| `install.sh APK` | Checks the APK is an Obhijatra test build, then installs it (replacing an older copy) |
| `uninstall.sh [APP_ID]` | Removes a test build and its test data (default `io.github.obhijatra.app.debug`) |
| `device-facts.sh [--out FILE]` | Reads the phone's facts as a Markdown table: model, Android version, security patch, chip, processor types (ABIs), RAM, Java heap limits, screen size and density, battery. Flags a change in the heap limit (expected `256m`) |
| `cold-start.sh [--runs N]` | Opens the test app from cold N times (default 10) with Android's own timer (`am start -W`) and reports each time and the median |
| `meminfo.sh [--out FILE]` | Records the running test app's memory (`dumpsys meminfo`): total PSS, Java heap, native heap, code and graphics |
| `logcat.sh --out FILE [--since TIME]` | Saves the filtered log of the test app |
| `session.sh APK` | Does all of the above in order and saves everything in `/mnt/hdd/obhijatra-builds/sessions/<date-time>/` |
| `lib.sh` | Shared helpers used by the scripts (not run on its own) |

Each script prints its own plain-English help with `--help`.

## A typical session

```bash
apk="$(tools/device/fetch-apk.sh | tail -n 1)"   # newest passing test build from main
tools/device/session.sh "$apk"                    # facts, install, cold start, memory, log
tools/device/uninstall.sh                         # remove the test build afterwards
```

## Words used here

- **Cold start**: opening the app when it is not running at all. `TotalTime` is the time in milliseconds from the request to the first drawn screen, as Android measures it.
- **PSS** (proportional set size): the app's fair share of the phone's memory, counting shared parts in proportion. The memory pass marks use it.
- **Java heap**: the memory for the app's Java and Kotlin objects. Android stops an app that goes over the heap limit (`dalvik.vm.heapgrowthlimit`, 256 MB on the A03s) with an out-of-memory error.
- **Debug build**: a test build that Android runs without compiling it ahead of time, so it starts more slowly than the real app will. Cold-start pass marks apply to optimised builds (see the build plan, spike S-18-1).

## Needs

`adb` (Android SDK platform-tools), `aapt2` (Android SDK build-tools), the GitHub CLI `gh` (signed in), `jq`, `unzip` and `sha256sum`. Settings can be changed with `ADB`, `ANDROID_HOME`, `ANDROID_SERIAL` (if more than one phone is connected), `OBH_BUILDS` (results folder) and `OBH_APP_ID`.
