<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Which browsers can be used

Obhijatra runs in a browser: the website for the office, the collection app for phones and computers, forms that are opened with a link, and live sessions. Any of these four will do, if it is not older than this:

| What for | Chrome | Edge | Firefox | Safari |
|---|---|---|---|---|
| Collecting, forms opened with a link, live sessions, and the work in the office | 107 | 107 | 104 | 16.4 |
| Making forms: the form builder, and turning a spreadsheet into a form | 119 | 119 | 124 | 17.4 |

The first row is from between August 2022 and March 2023, the second from between October 2023 and March 2024. A newer one is always better, also because thieves know the holes of the old ones.

- **iPhone and iPad:** every browser there works like the Safari of the same device, also one that is called Chrome or Firefox. So what counts is the version of iOS or iPadOS: 16.4 or newer.
- **Android phones:** Chrome, Edge and Firefox are updated from the app store, also on an old phone.
- **Browsers built on Chrome,** such as Samsung Internet, Opera and Brave, work if the Chrome inside them is new enough. They are not tried.

## When a browser is too old

The collection app and a form opened with a link say so before anybody types an answer: "This browser is too old", or, when the page cannot run there at all, a few lines in English and Bangla after five seconds. Update the browser: whatever is stored on the device stays there. Another browser on the same device does not have it.

To see which version a browser has: in Chrome and Edge open the menu, then **Help** or **Settings**, then **About**. In Firefox open the menu, then **Help**, then **About Firefox**. On an iPhone open **Settings**, then **General**, then **About**.

## How sure this is

Every change is tried in current versions of Chromium, Firefox and WebKit, which are the insides of Chrome and Edge, of Firefox and of Safari. In the oldest versions of the list nobody has tried it: the numbers come from what the website is built with and from what it asks of a browser.

What a browser can do since when was compared with [MDN's compatibility data](https://github.com/mdn/browser-compat-data) (version 8.1.14, read on 1 January 2027). A test looks through the website for the newer things known to us without which a page could not be used or would mislead; the form builder, which needs newer browsers, is left out of the part about the looks of a page. This is known to be missing in the oldest versions:

- **Firefox before 112** does not hold a form still while it is being saved (`inert`). Wait until it is saved before you go on typing.
- **Some things only look plainer,** such as the edges of a long list or the breaks in a heading.
