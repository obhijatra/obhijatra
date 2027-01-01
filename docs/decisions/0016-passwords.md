<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0016 Passwords do not run out, and nobody is told to take another one

1 January 2027. Accepted.

**Decision.** A password of the website stays good until somebody changes it. The server does not ask for a new one after some months, and it keeps no list of a person's earlier passwords, so nobody is stopped from taking one of them again. There are no rules about capitals, digits and signs either.

What the server does ask for: at least 10 characters. Refused are some 70 words that come to everybody's mind, whatever digits and signs stand around them; digits and signs alone, unless there are 16 or more; one letter again and again; the person's own name or address, or at set-up the name of the organisation, with fewer than six characters around it; and more than 1,024 characters. Every code of Unicode counts as one character, as the guideline below asks: a letter or a digit counts the same in Bangla as in English, and a Bangla vowel sign counts as well (`TestPasswordsInEveryScript`). Ten wrong passwords in a row lock the account for 15 minutes ([0007](0007-identity.md)). Passwords are stored with Argon2id. When a later version stores them with stronger settings, each one follows at the next sign-in.

**Why.** NIST, the American institute for standards, forbids an end date and rules about characters in its guideline: "Verifiers and CSPs SHALL NOT require subscribers to change passwords periodically", and neither may they ask for mixtures of kinds of characters. Only when there is evidence that a password has become known must it be changed ([SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html), section 3.1.1.2, August 2025). The reason stands in its [answers to questions](https://pages.nist.gov/800-63-FAQ/) about the edition before (B05): whoever knows that a password has to be changed soon chooses a weaker one, and the next one is often the old one with a larger number, which an attacker tries first. Both pages were read on 1 January 2027.

The guideline does not ask for a check against a person's earlier passwords; it only names it, in section 8, as one of the things that people should then be told. Such a check is there to keep people who have to change their password from going back to the old one. Here nobody has to, and whoever changes a password by themselves has a reason. The server would also have to keep the earlier ones, and a thief of the database would get more of them to try.

If a password has become known, the person changes it under **My account**, which signs out their other browsers. Somebody who manages people can also send a link for a new one.

**What this does not do.** In three points the server asks for less than the guideline:

- NIST wants new passwords to be compared with a list that holds common ones, and names passwords from break-ins as an example. The server's list is short, was not made from break-ins, and holds only words in Latin letters: পাসওয়ার্ড১২৩ is accepted. To ask a service on the internet is no way for an office without internet.
- NIST wants 15 characters where a password is all that is asked for, and 8 where there is a second step. Here 10 are enough in both cases. An organisation that wants more demands the second step, from everybody or from all who manage something.
- NIST wants a password to be switched off after at most 100 wrong tries in a row. Here the account opens again each time after 15 minutes, because otherwise a stranger who knows an address could keep its owner out for good ([0007](0007-identity.md)).

**Turned down.** An end date as a setting, for organisations whose rules still ask for one: a switch that makes passwords worse. A longer list of passwords from break-ins inside the program stays possible, and would need no new decision.
