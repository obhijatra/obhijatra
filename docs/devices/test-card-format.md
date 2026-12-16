# Test card format for the Galaxy A03s

> **Format agreed with the owner on 16 December 2026.** He answered the four open questions of the draft, choosing the recommended option each time (see "What was agreed" at the end). This page is now the format every test card follows.

Based on the owner action guide sections 10 and 11 and the build plan section 6 ("How the owner tests on his A03s") in the private planning repository, and the test plan section 7.2 (the A03s and its care rules). Build plan section 4.1, Wave 0, "Device harness": "the test-card format agreed with the owner".

## In plain English

- A **test card** is one page of numbered steps that the owner follows on the Galaxy A03s test phone when Claude says "Milestone [name] is ready for your check". A **milestone** is a point where the owner checks the app on his own phone before Claude moves on.
- **Cards come on screen.** Claude sends each card as a message or a page that the owner opens on his Mac or everyday phone. No printer is needed, and the A03s stays free for the test itself. The owner replies in the **Claude app**.
- At every feature milestone there are **two cards side by side**: the milestone's own card and the **standard checks card** (below). Each stays within 20 steps.
- Each step is **one action**, written in English, and says **what you should see**, with the **Bangla words** you should see where the app shows Bangla. Each step has a **Pass** box and a **Fail** box to help you keep track.
- Claude writes the 10 to 20 steps for each card. The owner does them, keeps track of which passed and failed, and notes anything odd as a **Problem**.
- At the end the owner replies in the Claude app: "pass", or the numbers of the steps that failed and what he saw. Claude then files the problems.

## Rules every card follows

1. 10 to 20 numbered steps, one action per step.
2. Steps are written in English. Each says what you should see; where the app shows Bangla, the step gives the Bangla words you should see on screen. The card's own wording stays in English, so it needs no Bangla approval; the app's Bangla wording stays a draft until the owner (or his named reviewer) approves it.
3. Only the test forms and made-up answers Claude gives you. Never real people's names, answers or phone numbers.
4. Never sign in or out of an account, and never open other apps. The one exception: when a step says so, you may use the phone's own **Settings** app and quick settings (for example aeroplane mode or text size); a later step on the same card always sets them back. Steps that delete data (uninstalling, "Clear storage", wrong PINs) touch only Obhijatra's test apps, and the card says so at the top.
5. A step that restarts the phone, drains the battery or fills storage is marked ⚠ and is done only after your yes.
6. A screen path Claude has not checked on the A03s is marked UNVERIFIED.
7. If a step is unclear, count it as **Fail** and write "unclear". That is a fault in the card, not in you.
8. Cards come on screen (a message or a page on your Mac or everyday phone), and you reply in the Claude app. Nothing needs printing.
9. The standard checks (owner guide 11d) have their own card, done at every feature milestone beside the milestone's own card, so neither card goes over 20 steps.

---

## The card (template: one page)

**Test card: [milestone name]**

| | |
|---|---|
| App version on the app's **About** screen (you note this) | ____________ |
| Date, for example 16 December 2026 (you note this) | ____________ |
| Start: time / battery (you note this) | ____ : ____ / ______ % |
| End: time / battery (you note this) | ____ : ____ / ______ % |
| Expected time (Claude fills this in) | about ____ minutes |
| Steps that delete data or restart the phone (Claude fills this in) | ____________ |

On screen you may not be able to type in the blanks: just send the four values marked "you note this" with your reply.

**Before you start** (owner guide 11a)

- ☐ The battery is above 50%.
- ☐ The phone is plugged into the laptop (unless Claude says otherwise).
- ☐ You have Claude's test forms and made-up answers, and nothing real.

**Steps** (if you cannot tick the boxes on screen, just note the numbers of any steps that failed)

| No. | Do this (one action) | You should see | Pass | Fail |
|---|---|---|---|---|
| 1 | | | ☐ | ☐ |
| 2 | | | ☐ | ☐ |
| … | | | ☐ | ☐ |
| 20 | | | ☐ | ☐ |

**Problems** (one line each in your reply, in this order; take a screenshot if you can: press the side key and the volume-down key together)

| Step no. | What happened (one sentence) | How bad? Blocker / Major / Minor / Cosmetic | Happens again? Yes / No / Sometimes | Screenshot? |
|---|---|---|---|---|
| | | | | |
| | | | | |
| | | | | |

How bad: **Blocker** = data lost, or the app cannot be installed or opened; **Major** = a feature does not work; **Minor** = it works, but is wrong or confusing; **Cosmetic** = it only looks wrong (owner guide 10d).

**Your reply to Claude** (in the Claude app)

1. If every step passed, send: `Card [milestone name]: pass`, with the four values you noted at the top.
2. Otherwise send: `Card [milestone name]: steps [numbers] failed`, with the four values you noted at the top, followed by your Problems lines.
3. When both of the milestone's cards are done (its own card and the standard checks card), send `Milestone [name]: approved` or `Milestone [name]: not approved, because …` (owner guide 11e).
4. Write the result in your paper log.

**Security problems** (for example someone else's data appears, or the app opens without its PIN): do not post them on GitHub. Tell Claude privately in the Claude app (owner guide 10d).

---

## The standard checks card

At every feature milestone, Claude sends this card beside the milestone's own card. It holds the standard checks of owner guide 11d, one action per step. This first version is written before the app exists, so the "You should see" column is in English only; once the app has Bangla wording, Claude adds the Bangla words you should see.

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

Steps 7 and 9 (aeroplane mode, in quick settings) and steps 15 to 20 (text size, in the Settings app) are the uses of the phone's own settings that rule 4 allows; each is set back on this card. If the milestone's build arrived as an update, Claude adds "your earlier unfinished forms are still there" to that milestone's own card (owner guide 11d, step 19), so this card stays within 20 steps.

---

## What was agreed (16 December 2026)

Format agreed with the owner on 16 December 2026. He answered the draft's four questions, each with the option Claude recommended:

1. **On screen, not paper.** Claude sends each card as a message or a page you open on your Mac or everyday phone, and you reply in the Claude app. No printer is needed, and the A03s stays free for the test.
2. **The standard checks have their own card**, done at every feature milestone beside the milestone's own card, so each card stays within 20 steps.
3. **English steps, showing the Bangla words you should see.** The card's own wording needs no Bangla approval; the app's Bangla wording stays a draft until you or your named reviewer approve it.
4. **The phone's own Settings and quick settings** (for example aeroplane mode and text size) may be used only when a step says so, and are always set back on the same card (rule 4). The build plan (section 6) says test cards never touch other apps; this is the one agreed exception, because these steps are the only way to check offline working and large text on a real phone.
