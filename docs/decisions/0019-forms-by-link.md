<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0019 Forms by link: sealed in the browser, no account, no trace

31 December 2026. Accepted.

**Decision.** A link carries a random token after `#`, so it never reaches a log. The page shows the form with the same engine and pages as the collection app. Finished answers are always sealed in the browser, as on a phone: to the server's keys, or to the organisation's own when the form is end-to-end encrypted. They wait in the browser until the server has confirmed them. Three kinds: open to all, once per browser, and one link per person made from a shared list, where the server itself takes only one record each. Against programs that fill in forms: a limit per network address, a limit of records, and if wanted a small sum. The format is [`contracts/public-v1.md`](../../contracts/public-v1.md).

**Why.**

- One way of sealing means one piece of code to check, and answers that wait on a shared computer cannot be read there.
- Files go up one by one before the record, each named by its fingerprint. After a cut only the file that was on its way is sent again. The server hands out a receipt for each that only it can make, so it needs no table of strangers' uploads.
- A pass that the server gives out when the page opens says when that was. So answers that somebody had begun before the end can still come for a day.
- The sum is made by the server, in digits, in any language, and needs no outside service. It stops simple programs, not a person who writes one for this server. The limits do the rest.
- Links belong to the project, not to whoever made them, so they go on when that person leaves. Everybody with the right to look after links sees all of them.

**What follows.** "Once per browser" is a help against mistakes, and the pages say so. A form that reads a shared list can have a link only when somebody who may see the whole list says that its rows may go to everyone with the link. What a public record asks of a shared list always waits for a person.

Every record by a link has a random ID, also where the form would make one from an answer, such as a name or a number. When somebody at the office corrects such a record, the form makes its own ID again.

**Turned down.**

- *A picture puzzle or a service that watches visitors:* sends people's data to another company, and shuts out people who cannot see well.
- *Letting the browser do long sums before sending:* costs battery and minutes on a cheap phone, and nothing to whoever has a fast computer.
- *The token in the path or the query:* it would stand in the log of every proxy on the way.
- *Keeping an ID that the form makes from an answer:* a stranger could take it before the person who has it sends from a phone, could ask the server which IDs are there, and two people of one name would stand in each other's way.
- *Accounts for people who answer:* another password to forget, and personal data that nobody asked for.
