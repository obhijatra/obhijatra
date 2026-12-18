# Exported components

Protected list (CODEOWNERS: /docs/security/). The build compares the merged AndroidManifest.xml of every app build
variant with the rows below, and stops with OBHIJATRA_MANIFEST_RULES if they differ in either direction (IC-117; test
plan SE-02; build plan 2.7). Changing a row needs the owner's written yes.

An exported component is a screen (activity), background service, broadcast receiver or data provider that other
apps on the phone can start or call. Each row is one intent filter (the kinds of request a component answers).

Rows are matched by module folder: a row applies only to the module whose folder it names.

- Module: the module's folder from the repository root, so another build's ":app" never uses these rows.
- Build types: "all", or a list such as "debug, benchmark".
- Permissions: the permission another app must hold to call it, or "-".
- Actions, Categories, Data: one intent filter's, or "-".
- Why: the reason, in plain English (not compared).

Data holds one intent filter's `<data>` elements, separated by ";", each written as `name=value` words (for example
`scheme=content mimeType=application/zip`). Inside a Component, Permissions, Actions, Categories or Data value, a space
and the characters % | ; , \` \\ < > & are written as %XX (for example %20 for a space). No cell, Why included, may
hold \\ < > or & written plainly, because a web page could hide text with them.

When the check fails it prints the rows it found, in this format, for review.

<!-- exported-components:begin -->
| Module | Build types | Kind | Component | Permissions | Actions | Categories | Data | Why |
|---|---|---|---|---|---|---|---|---|
| android/app | all | activity | io.github.obhijatra.app.MainActivity | - | android.intent.action.MAIN | android.intent.category.LAUNCHER | - | The app's icon on the phone's home screen (the launcher). |
| android/app | all | receiver | androidx.profileinstaller.ProfileInstallReceiver | permission=android.permission.DUMP | androidx.profileinstaller.action.BENCHMARK_OPERATION | - | - | AndroidX Profile Installer, from Compose: installs the app's speed profile. Only the phone's own system tools hold the DUMP permission. |
| android/app | all | receiver | androidx.profileinstaller.ProfileInstallReceiver | permission=android.permission.DUMP | androidx.profileinstaller.action.INSTALL_PROFILE | - | - | As above. |
| android/app | all | receiver | androidx.profileinstaller.ProfileInstallReceiver | permission=android.permission.DUMP | androidx.profileinstaller.action.SAVE_PROFILE | - | - | As above. |
| android/app | all | receiver | androidx.profileinstaller.ProfileInstallReceiver | permission=android.permission.DUMP | androidx.profileinstaller.action.SKIP_FILE | - | - | As above. |
<!-- exported-components:end -->
