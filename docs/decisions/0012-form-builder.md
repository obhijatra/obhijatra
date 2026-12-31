<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0012 The form builder edits the spreadsheet itself

27 December 2026. Accepted.

**Decision.** The form builder on the website has no form model of its own. It opens the workbook that the converter reads from an Excel file (`converter/workbook-model.md`), changes single cells and rows in it, and gives it back to the same converter. Every change is a function that takes a workbook and returns a new one, and shares all that stayed the same. Undoing is going back to the workbook before. What the builder does not know (columns, sheets, remarks, formulas, blocks of other programs) stays as it is and can be seen under "Other columns". Conditions are shown as rows of "question, is, value" when they have that shape, and as text when they do not.

The browser converts the form one second after the last change and saves it as a draft about three seconds after it. When the newest state has mistakes, the draft keeps the last form without mistakes beside the newer workbook and is marked "unfinished"; the server refuses to publish it. When somebody else has saved the draft meanwhile, nothing is overwritten: the person sees who changed what, and takes theirs or keeps their own as a copy.

**Why.** People who know XLSForm can go back and forth between Excel and the screen without losing anything, and there is only one way from a form to the devices, with one set of tests. Shared parts make a step of undo cost a few bytes even in a form with 1,000 questions. Nothing about a form is kept in the browser's storage, because lists of choices often hold names of people.

**Turned down.** A model of our own that is written out as a spreadsheet (it loses whatever that model has no place for); editing the XForm (there is no way from it back to a spreadsheet without loss); working together on one form letter by letter (much to build and to test for something that few teams need; a clear message is enough); a library for the outline or for dragging (one more thing to load and to keep up to date, for a few hundred lines).
