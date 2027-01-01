<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0018 Keys, a described API, and webhooks for other programs

31 December 2026. Accepted.

**Decision.**

- **Keys.** A person can make a key for a program. It names what the program may do, can be limited to one project, and always has an end date, at most a year away. With each request the server looks at what its owner may do *now* and at what the key names, and allows only what both allow. Only the routes that are made for programs take a key; all others refuse it.
- **A description.** Those routes are described by an OpenAPI document (a standard list of addresses, questions and answers that programs can read). It is made from the Go types, so it cannot differ from what the server does, and lies in `contracts/api-v1.json`, so a change to it shows in review.
- **Webhooks.** The server can tell another program when a record arrives, changes, is reviewed, deleted or restored. Each message is signed as the open Standard Webhooks specification describes. If the other side does not answer, the server tries again with growing pauses, for three days. The website shows the last messages with their answers, and each can be sent again.
- **Where webhooks may go.** Only to `https` addresses on the internet. The server looks at the network address at the moment it connects, so a name that points inside is refused too, and it follows no redirect. An administrator can name single computers inside the own network that may be reached.

**Why.** A key that can do what its owner could do on the day it was made would outlive the owner's rights. A list of routes for programs is short enough to keep stable for years. A webhook is a request that the server makes to an address that somebody typed; without the check, that somebody could use the server to look around in its own network.

**Turned down.**

- *Keys without an end:* they are forgotten and stay open.
- *All routes for keys:* then a key could make people and roles, and every page of the website would have to stay as it is for ever.
- *One switch that opens the whole own network to webhooks:* whoever looks after one project could then use it to look at every computer there.
- *Our own way of signing:* programs in many languages know Standard Webhooks already.
