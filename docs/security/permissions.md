# What the app may ask of the phone

A permission lets an app use something of the phone, such as the camera. The build reads the finished manifest of every
build of the app, with everything that libraries add to it, and stops with `OBHIJATRA_MANIFEST_RULES` if it does not ask
for exactly what is in this table: one permission more or less, or the same with other limits, such as `maxSdkVersion`.
The same goes for parts of a phone without which the app could not be installed (`uses-feature` that is required) and
for questions about which other apps are there (`queries`). The app has none of these two today.

| Module | Build types | Element | Name | Limits | Brought by | Why |
|---|---|---|---|---|---|---|
| android/app | all | uses-permission | android.permission.INTERNET | - | :sync:android | Fetches forms from the organisation's own server and sends records to it. The app speaks to no other server than that of a link which the person has opened or typed. |
| android/app | all | uses-permission | android.permission.ACCESS_NETWORK_STATE | - | :sync:android | Sees whether there is a network, and whether it costs money, before it sends. |
| android/app | all | uses-permission | android.permission.ACCESS_LOCAL_NETWORK | - | :sync:android | From Android 17 a server in the same office or house can be reached only with it. The person is asked, and only if the server is there. |
| android/app | all | uses-permission | android.permission.RECEIVE_BOOT_COMPLETED | - | The library WorkManager | Records that wait are sent after a restart of the phone, without anybody opening the app. |
| android/app | all | uses-permission | android.permission.CAMERA | - | :capture | Scans codes, to join a server and in forms, and takes the photographs that a form asks for. The person is asked when they first start one of these. |
| android/app | all | uses-permission | android.permission.ACCESS_FINE_LOCATION | - | :capture | The place, line or area that a form asks for. The person is asked when they first start to answer such a question. Never in the background. |
| android/app | all | uses-permission | android.permission.ACCESS_COARSE_LOCATION | - | :capture | Android lets a person give only the rough place, and wants this one to be asked for together with the exact one. |
| android/app | all | permission | ${applicationId}.DYNAMIC_RECEIVER_NOT_EXPORTED_PERMISSION | protectionLevel=signature | The library AndroidX Core | A permission of our own that only this app can hold. On Android 12 and older it keeps other apps from sending messages to receivers that are for the app alone. |
| android/app | all | uses-permission | ${applicationId}.DYNAMIC_RECEIVER_NOT_EXPORTED_PERMISSION | - | The library AndroidX Core | The app holds that permission of its own. |

## Changing the table

When the check fails, its message has the missing rows ready to be copied, with a `?` where words belong. Before a row
goes in:

1. Ask if the app needs it. A permission that only a library wants, for something that we do not use, is taken out of the
   app's manifest with `tools:node="remove"`. Then no row is needed.
2. A new permission belongs into the manifest of the module that uses it, not into that of the app.
3. Say in one sentence each who brings it and what the person with the phone gets from it. What an organisation or the
   people it asks have to know belongs into the privacy texts as well.

How the table is written:

- **Module** is the folder of the app; **Build types** is `all`, or those that have it, such as `debug, release`.
- **Element** is the name of the element in the manifest: `uses-permission`, `uses-permission-sdk-23`, `permission`,
  `uses-feature`, or `queries` and what is asked for, such as `queries package`.
- **Limits** are the other attributes, such as `maxSdkVersion=28`; `-` means "none".
- `${applicationId}` stands for the ID of the app, which differs between builds.
- The cells from **Element** to **Limits** are compared letter by letter, so copy them as they are printed.
