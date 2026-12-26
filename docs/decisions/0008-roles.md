<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0008 Capabilities, roles and row limits checked in one place

26 December 2026. Accepted.

**Decision.** Named capabilities (such as `submission.review`); the full list is `authz.Catalogue`. A role is a named set of them. Ready-made roles cover common jobs; administrators can make their own. A person receives a role for the whole server or for one project, optionally limited to certain rows: only their own records, or records where a field equals a property of the person (for example district). One package decides (`authz.Decide`, `authz.Filter`); the default is no. Store functions take the resulting scope as an argument.

**No one can give away what they do not have.** Granting a role needs every capability in it, in the same place.
- *Records.* A limit to certain records is compared by value: someone who sees the records of Dhaka can give that limit only to a person whose district is also Dhaka. An empty property never matches anything. Changing a person's properties or e-mail address needs the same rights as acting as them, except the properties of someone who only fills in forms, which show nobody anything.
- *Time.* A role that ends can pass on *sensitive* capabilities (marked in the catalogue) only until its own end. Others, such as those of a collector, may last longer, so that a temporary project manager can still build a team. Taking a role away is not limited in this way.
- *Acting as someone.* A password link needs everything the person has, for as long as they have it. Two rights are left out where the maker can see the project: seeing that it exists (`project.read`) and sending records (`submission.create`). So a manager can help the collectors of their projects, also when the manager's own role ends first. A device code needs the same, but people managers may also make one for a person whose rights are nothing more than `project.read` and `submission.create`: setting up phones is their job. Both are checked again when they are used, and end with a new password, with switching the person off, and when whoever made them is switched off or no longer holds the rights.

**Rights end at once.** They are checked when a request arrives, again when all of its body is there, and for changes to accounts, roles, links, codes and projects once more in the transaction that saves the change. So after someone is switched off, a role has ended or been taken away, or a new password has ended the other sessions, nothing that was sent before is still carried out, however slowly it arrives. What is not promised: an answer that is already on its way, such as a large download, is sent to the end.

No one can change their own grants. The last owner cannot be removed: at least one person must hold the owner role without an end date, be active, and have an address and a password to sign in with.

**Turned down.** A policy language (Cedar, OPA, Casbin): more power than needed and another thing to get wrong; hiding buttons in the website as the control: buttons are hidden for clarity only, the server decides.
