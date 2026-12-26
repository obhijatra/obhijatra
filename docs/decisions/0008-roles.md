<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0008 Capabilities, roles and row limits checked in one place

26 December 2026. Accepted.

**Decision.** Named capabilities (such as `submission.review`); the full list is `authz.Catalogue`. A role is a named set of them. Ready-made roles cover common jobs; administrators can make their own. A person receives a role for the whole server or for one project, optionally limited to certain rows: only their own records, or records where a field equals a property of the person (for example district). One package decides (`authz.Decide`); the default is no. Store functions take the resulting scope as an argument.

**No one can give away what they do not have.** Granting a role needs every capability in it, in the same place.
- *Records.* A limit to certain records is compared by value: someone who sees the records of Dhaka can give that limit only to a person whose district is also Dhaka. An empty property never matches anything. Changing a person's e-mail address needs the same rights as a password link for them, and changing their properties the same as a device code: a new address is where a password link goes, and properties can decide which records and which rows of a shared list someone gets.
- *Time.* A role that ends can pass on *sensitive* capabilities (marked in the catalogue) only until its own end. Others, such as those of a collector, may last longer, so that a temporary project manager can still build a team. Taking a role away is not limited in this way. A role that has ended can be given again and is then replaced. One that still runs must be taken away first (`role_already_given`), so that nobody changes its end or its rows by accident.
- *Acting as someone.* A password link needs everything the person has, for as long as they have it. Two rights are left out where the maker can see the project: seeing that it exists (`project.read`) and sending records (`submission.create`). So a manager can help the collectors of their projects, also when the manager's own role ends first.
- *Connecting a device as someone.* A device code needs all of that and more. A device receives the rows of the shared lists that its forms use, although collectors do not hold `list.read` themselves. So whoever makes the code must hold `list.read` wherever the person fills in forms, for all rows and for as long as that role lasts. The password must have been entered within the last ten minutes. The ready-made people manager therefore makes accounts, and supervisors, project managers and administrators connect the phones. What a device shows is listed in [limits.md](../security/limits.md).
- *Who may make links and codes.* People with `people.manage`, and in a project where the person works now those with `team.manage` (password links) or `devices.manage` (device codes). One function decides (`mayMake` in `server/internal/people`), when a link or code is made and again when it is used. Both therefore end when whoever made them is switched off, loses that task or no longer holds the rights; and also with a new password and with switching the person off.

**Rights end at once.** They are checked when a request arrives, again when all of its body is there, and for changes to accounts, roles, links, codes and projects once more in the transaction that saves the change. So after someone is switched off, a role has ended or been taken away, or a new password has ended the other sessions, nothing that was sent before is still carried out, however slowly it arrives. What is not promised: an answer that is already on its way, such as a large download, is sent to the end.

No one can change their own grants. The last owner cannot be removed: at least one person must hold the owner role without an end date, be active, and have an address and a password to sign in with.

**Turned down.** A policy language (Cedar, OPA, Casbin): more power than needed and another thing to get wrong; hiding buttons in the website as the control: buttons are hidden for clarity only, the server decides.
