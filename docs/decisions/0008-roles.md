<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0008 Capabilities, roles and row limits checked in one place

26 December 2026. Accepted.

**Decision.** Named capabilities (such as `submission.review`); the full list is `authz.Catalogue`. A role is a named set of them. Ready-made roles cover common jobs; administrators can make their own. A person receives a role for the whole server or for one project, optionally limited to certain rows: only their own records, or records where a field equals a property of the person (for example district). One package decides (`authz.Decide`, `authz.Filter`); the default is no. Store functions take the resulting scope as an argument.

**No one can give away what they do not have.** Granting a role needs every capability in it. No one can change their own grants. The last owner cannot be removed.

**Turned down.** A policy language (Cedar, OPA, Casbin): more power than needed and another thing to get wrong; hiding buttons in the website as the control: buttons are hidden for clarity only, the server decides.
