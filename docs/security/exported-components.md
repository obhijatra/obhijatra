# What other apps can open

A part of the app (a window, a service, a receiver of messages, a store of data) is *exported* if other apps on the
phone may start it or talk to it. The build reads the finished manifest of every build of the app, with everything that
libraries add to it, and stops with `OBHIJATRA_MANIFEST_RULES` if it does not hold exactly the parts in this table: one
more, one less, or one with another permission or another filter.

| Module | Build types | Kind | Component | Permission needed | Actions | Categories | Data | Why, and what guards it |
|---|---|---|---|---|---|---|---|---|
| android/app | all | activity | io.github.obhijatra.app.MainActivity | - | android.intent.action.MAIN | android.intent.category.LAUNCHER | - | The app's symbol on the phone's start screen opens it. It takes nothing from who opens it, and the PIN comes before anything of a person is shown. |
| android/app | all | activity | io.github.obhijatra.app.MainActivity | - | android.intent.action.SEND | android.intent.category.DEFAULT | mimeType=text/plain | A link to join a server, shared from a message. Only the text is read. The app asks that server who it is and shows the answer; the code in the link is sent only once the person has agreed. |
| android/app | all | service | androidx.work.impl.background.systemjob.SystemJobService | permission=android.permission.BIND_JOB_SERVICE | - | - | - | Sending in the background: Android wakes the app through this part of the library WorkManager. Only Android itself can hold this permission. |

## Changing the table

When the check fails, its message has the missing rows ready to be copied, with a `?` where the reason belongs. Before a
row goes in:

1. Ask if other apps have to open this part at all. If not, set `android:exported="false"`, or take the part out of the
   app with `tools:node="remove"` if a library brings it and we do not need it. Then no row is needed.
2. If they do, say what guards it: a permission that only Android can hold, or how the app treats what it is given.

How the table is written:

- **Module** is the folder of the app; **Build types** is `all`, or those that have the part, such as `debug, release`.
- One row for each `<intent-filter>` of a part. `-` means "none". The kind of an alias says which activity it opens.
- The cells from **Kind** to **Data** are compared letter by letter, so copy them as they are printed. Spaces and signs
  that would not be seen on a web page or would break the table are printed as `%20` and the like.

What this check does not see: parts that the running app opens to others by code (`registerReceiver`), and files that it
passes to other apps on purpose.
