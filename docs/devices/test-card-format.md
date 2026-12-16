# Test card format for the Galaxy A03s (DRAFT, for the owner's agreement)

> **DRAFT, 16 December 2026.** Claude proposes this format; it is not agreed yet. The owner says yes, or what to change (see "To agree" at the end). Until then nothing here is a rule.

Based on the owner action guide sections 10 and 11 and the build plan section 6 ("How the owner tests on his A03s") in the private planning repository, and the test plan section 7.2 (the A03s and its care rules). Build plan section 4.1, Wave 0, "Device harness": "the test-card format agreed with the owner".

## In plain English

- A **test card** is one page of numbered steps that the owner follows on the Galaxy A03s test phone when Claude says "Milestone [name] is ready for your check". A **milestone** is a point where the owner checks the app on his own phone before Claude moves on.
- Each step is **one action**, says **what you should see**, and has a **Pass** box and a **Fail** box.
- Claude writes the 10 to 20 steps for each milestone. The owner does them, ticks the boxes and notes anything odd in the **Problems** box.
- At the end the owner replies "pass", or the numbers of the steps that failed and what he saw. Claude then files the problems.

## Rules every card follows

1. 10 to 20 numbered steps, one action per step.
2. Each step says what you should see, in English, plus the Bangla words once the app has Bangla wording the owner (or his named reviewer) has approved.
3. Only the test forms and made-up answers Claude gives you. Never real people's names, answers or phone numbers.
4. Never sign in or out of an account, and never open other apps. One exception (question 4 below): when a step says so, you may use the phone's own **Settings** app and quick settings (for example aeroplane mode or text size); a later step on the same card always sets them back. Steps that delete data (uninstalling, "Clear storage", wrong PINs) touch only Obhijatra's test apps, and the card says so at the top.
5. A step that restarts the phone, drains the battery or fills storage is marked ⚠ and is done only after your yes.
6. A screen path Claude has not checked on the A03s is marked UNVERIFIED.
7. If a step is unclear, tick **Fail** and write "unclear". That is a fault in the card, not in you.

---

## The card (template: fits on one A4 page)

**Test card: [milestone name]** (DRAFT format)

| | |
|---|---|
| App version on the app's **About** screen | ____________ |
| Date (for example 16 December 2026) | ____________ |
| Start: time / battery | ____ : ____ / ______ % |
| End: time / battery | ____ : ____ / ______ % |
| Expected time (Claude fills this in) | about ____ minutes |
| Steps that delete data or restart the phone (Claude fills this in) | ____________ |

**Before you start** (owner guide 11a)

- ☐ The battery is above 50%.
- ☐ The phone is plugged into the laptop (unless Claude says otherwise).
- ☐ You have Claude's test forms and made-up answers, and nothing real.

**Steps**

| No. | Do this (one action) | You should see | Pass | Fail |
|---|---|---|---|---|
| 1 | | | ☐ | ☐ |
| 2 | | | ☐ | ☐ |
| … | | | ☐ | ☐ |
| 20 | | | ☐ | ☐ |

**Problems** (one line each; take a screenshot if you can: press the side key and the volume-down key together)

| Step no. | What happened (one sentence) | How bad? Blocker / Major / Minor / Cosmetic | Happens again? Yes / No / Sometimes | Screenshot? |
|---|---|---|---|---|
| | | | | |
| | | | | |
| | | | | |

How bad: **Blocker** = data lost, or the app cannot be installed or opened; **Major** = a feature does not work; **Minor** = it works, but is wrong or confusing; **Cosmetic** = it only looks wrong (owner guide 10d).

**Your reply to Claude** (in the Claude app)

1. If every step passed, send: `Card [milestone name]: pass`.
2. Otherwise send: `Card [milestone name]: steps [numbers] failed`, followed by your Problems lines.
3. Then send `Milestone [name]: approved` or `Milestone [name]: not approved, because …` (owner guide 11e).
4. Write the result in your paper log.

**Security problems** (for example someone else's data appears, or the app opens without its PIN): do not post them on GitHub. Tell Claude privately in the Claude app (owner guide 10d).

---

## Example: the standard checks as a card

The standard checks that apply at every feature milestone (owner guide 11d), written one action per step. There is no app to check yet, so the "You should see" column is in English only.

| No. | Do this (one action) | You should see | Pass | Fail |
|---|---|---|---|---|
| 1 | Open **Obhijatra TEST**. | It opens within a few seconds and does not close by itself. | ☐ | ☐ |
| 2 | Open the **About** screen. | The version in Claude's message, and the words "not yet independently audited". | ☐ | ☐ |
| 3 | Switch the app's language to **বাংলা**. | Bangla letters look right: no boxes, no broken joins. | ☐ | ☐ |
| 4 | Switch the language back to **English**. | English again. | ☐ | ☐ |
| 5 | Fill in Claude's sample form to the end. | The form finishes without an error. | ☐ | ☐ |
| 6 | Go back and change one answer. | The questions that depend on it change to match. | ☐ | ☐ |
| 7 | Turn on aeroplane mode (swipe down from the top and tap the aeroplane). | The aeroplane symbol at the top of the screen. | ☐ | ☐ |
| 8 | Fill in and finish another form. | It does **not** say "Sent"; it says it is waiting. | ☐ | ☐ |
| 9 | Turn aeroplane mode off. | The form sends by itself; "Sent" appears only after the server confirms. | ☐ | ☐ |
| 10 | Start a new form and answer three questions. | Your three answers. | ☐ | ☐ |
| 11 | Close the app from the recent-apps screen (swipe it away). | The app disappears from the list. | ☐ | ☐ |
| 12 | Open the app again. | The three answers are still there. | ☐ | ☐ |
| 13 | ⚠ Restart the phone. | The phone starts again. | ☐ | ☐ |
| 14 | Open the app. | Your data is still there. | ☐ | ☐ |
| 15 | Open **Settings** (path in steps 15 to 17 UNVERIFIED on the A03s). | The Settings list. | ☐ | ☐ |
| 16 | Tap **Display**. | The Display settings. | ☐ | ☐ |
| 17 | Tap **Font size and style**. | A slider for the text size. | ☐ | ☐ |
| 18 | Drag the text size slider to the largest. | Bigger text in Settings. | ☐ | ☐ |
| 19 | Open Obhijatra. | Every screen you open is still readable; nothing is cut off. | ☐ | ☐ |
| 20 | Set the text size back to where it was, the same way. | Normal-size text again. | ☐ | ☐ |

If the milestone's build arrived as an update, Claude adds "your earlier unfinished forms are still there" to that milestone's own card (owner guide 11d, step 19), so this card stays within 20 steps.

---

## To agree (the owner's answers make this format final)

1. **Paper or screen?** ★ **Screen:** Claude sends each card as a message or a page you open on your Mac or everyday phone, and you reply in the Claude app (no printer needed; the A03s stays free for the test). *Paper:* print and tick with a pen (needs a printer; easy to keep with your paper log).
2. **Standard checks: their own card, or merged into each milestone's card?** ★ **Their own card**, done at every feature milestone beside the milestone's card: each stays within 20 steps. *Merged:* one card, but often more than 20 steps.
3. **Card language?** ★ **English steps with the Bangla words you should see** (Bangla wording stays a draft until you or your named reviewer approve it). *All in Bangla:* every card's own wording would then need that approval too.
4. **Phone settings in cards?** The build plan (section 6) says test cards never touch other apps, but the standard checks in the owner guide (section 11d, steps 7 and 13 to 18) ask you to use aeroplane mode and the **Settings** app's text size. ★ **Allow just these, always set back on the same card** (rule 4 above): they are the only way to check offline working and large text on a real phone. *No settings at all:* drop steps 7 to 9 and 15 to 20 of the example, so offline sending and large text go unchecked on the A03s.
