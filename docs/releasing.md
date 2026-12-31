<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Releasing the server

GitHub builds, tries and signs a release and leaves it as a draft, which only the project's own people can see. The owner publishes it; nobody and nothing else does.

The names of buttons are those in GitHub's documentation on 31 December 2026. No release has been made this way yet, so a button may be named a little differently.

## Before

1. In [`server/internal/changes/CHANGES.md`](../server/internal/changes/CHANGES.md) the newest version stands first, with the day of its release: `## 0.1.0, 5 March 2027`. Below it is what people will notice and what they have to do, in plain words, because the program shows this text before an update, and the page of the release shows it too.
2. That change is on `main`, and "Server and website: everything passed" is green there.

The number has three parts. The last one grows when only faults were corrected, the middle one when there is something new, and the first one when somebody has to do something by hand.

## Making the draft

1. Open [Actions, "Prepare a release of the server"](https://github.com/obhijatra/obhijatra/actions/workflows/release.yml).
2. Press **Run workflow**, leave the branch `main`, type the version, such as `0.1.0`, and press the green **Run workflow**.
3. Wait about 15 minutes, until there is a green tick. If there is a red cross, open it: it says what is missing. Nothing has been published then. When that is put right, begin again with step 1: **Re-run jobs** would take the text from before.

## Publishing it

1. Open [Releases](https://github.com/obhijatra/obhijatra/releases) and there the draft "Obhijatra server", and press the pencil (**Edit**).
2. Read it. It must say "Not yet independently audited" as long as that is true.
3. Leave **Set as the latest release** ticked: `obhijatra update` looks for the release with that mark. So a release of anything else in this repository, such as the Android app, must never have it.
4. Press **Publish release**. This cannot be taken back completely: somebody may have fetched it by then.
5. A few minutes later "Container image" under Actions is green as well.

**Only the first time**, because GitHub keeps a new image private: open the [image's settings](https://github.com/orgs/obhijatra/packages/container/obhijatra/settings), press **Change visibility**, choose **Public** and type the name that it asks for. GitHub does not let anybody make it private again.

**Worth switching on once, before the first release:** in the repository's Settings, under **Releases**, tick **Enable release immutability**. Then nobody, not even with the owner's account, can exchange a file of a release after it is published.

## What each release holds

| File | For |
|---|---|
| `obhijatra-<version>-<system>-<processor>` | the program, for Linux (two kinds of processor), Windows and macOS |
| `release.json` | tells `obhijatra update` which file is for which computer, with size and checksum |
| `SHA256SUMS` | the checksums, for checking by hand |
| `obhijatra-<version>-contents.cdx.json` | every library of others inside, with version and licence, in a form that other programs read (CycloneDX) |
| `obhijatra-<version>-licences.txt` | the licence texts of those libraries |
| `compose.yaml` | for running the server in a container |

GitHub signs for each file except `SHA256SUMS` from which commit and by which workflow it was made. The image is made from the same programs, after that check, and is signed in the same way. There is no key for this that somebody could lose or steal: GitHub makes one for a few minutes each time, and writes down publicly that it did.

### Checking a file

With [GitHub's command line](https://cli.github.com), after `gh auth login` once:

`gh attestation verify <file> --repo obhijatra/obhijatra --signer-workflow obhijatra/obhijatra/.github/workflows/release.yml --source-ref refs/heads/main`

The last two options matter. Without them it would also accept what any other workflow of this repository, or somebody's branch, has made. `SHA256SUMS` shows only that a file arrived whole.

What is missing: the program itself does not check that signature when it updates ([decision 0014](decisions/0014-installing.md)), and neither Microsoft nor Apple knows the programs, so Windows and macOS warn before they open them. Both need keys or paid accounts of the owner.

## When a release turns out to be bad

Do not exchange its files. Correct the fault, and make the next version. Until that is out, open the version before the bad one under Releases, press the pencil and tick **Set as the latest release**: from then on nobody gets the bad one by `obhijatra update`. A server that has it already goes back with `obhijatra go-back`.

Sources, read on 31 December 2026: GitHub's documentation on [releases that cannot be changed](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/establish-provenance-and-integrity/prevent-release-changes), on [who may see an image](https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility), and on [signed statements](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds).
