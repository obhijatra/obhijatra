// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp

// Every part once, with invented wording, for GalleryTest.

@Composable
private fun say(english: String, bangla: String): String =
    if (LocalConfiguration.current.locales[0].language == "bn") bangla else english

@Composable
private fun typed(english: String, bangla: String = english): TextFieldState {
    val text = say(english, bangla)
    return remember { TextFieldState(text) }
}

@Composable
private fun Page(content: @Composable ColumnScope.() -> Unit) =
    DsScreen({ DsTopBar(say("Parts", "অংশগুলো"), leave = Leave.BACK) }) { DsPage(content = content) }

@Composable
internal fun TypeGallery() = Page {
    val text = say("Count every well once", "প্রতিটি নলকূপ একবার গুনুন")
    val rows = listOf(
        "36" to DsType.display, "28" to DsType.headlineL, "24" to DsType.headlineS, "20" to DsType.title,
        "18" to DsType.titleS, "17" to DsType.bodyL, "16" to DsType.body, "15" to DsType.label, "14" to DsType.caption
    )
    for ((size, style) in rows) Text("$text $size", style = style)
    Text("কী ক্ষী র্কি ষ্ট্রী ঊর্ধ্ব ৳১২,৩৪৫ · ß ç ő € “quoted” – 3–4", style = DsType.body)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(16.dp), itemVerticalAlignment = Alignment.CenterVertically) {
        DsMark()
        DsMark(size = 48.dp)
        Text(say("Obhijatra", "অভিযাত্রা"), style = DsType.headlineS)
    }
}

@Composable
internal fun ButtonGallery() = Page {
    DsButton(say("Send now", "এখনই পাঠান"), {}, kind = ButtonKind.FILLED, icon = DsIcons.Send, wide = true)
    DsButton(say("Save as draft", "খসড়া রাখুন"), {}, kind = ButtonKind.TONAL, wide = true)
    DsButton(say("Sending", "পাঠানো হচ্ছে"), {}, kind = ButtonKind.FILLED, busy = true, wide = true)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        DsButton(say("Take again", "আবার তুলুন"), {}, icon = DsIcons.PhotoCamera)
        DsButton(say("Not now", "এখন না"), {}, enabled = false)
        DsButton(say("Continue", "এগিয়ে যান"), {}, kind = ButtonKind.FILLED, enabled = false)
        DsButton(say("Next", "পরের"), {}, kind = ButtonKind.FILLED, trailing = DsIcons.ArrowForward)
        DsButton(say("Show help", "সাহায্য দেখুন"), {}, kind = ButtonKind.QUIET, trailing = DsIcons.ExpandMore)
        DsButton(say("Delete draft", "খসড়া মুছুন"), {}, kind = ButtonKind.DANGER, icon = DsIcons.Delete)
        DsButton(say("Remove photo", "ছবি সরান"), {}, kind = ButtonKind.QUIET_DANGER, icon = DsIcons.Delete)
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        DsIconButton(DsIcons.Lock, say("Lock", "তালা দিন"), {})
        DsIconButton(DsIcons.Star, say("Keep", "রাখুন"), {}, chosen = false)
        DsIconButton(DsIcons.Star, say("Keep", "রাখুন"), {}, chosen = true)
        DsIconButton(DsIcons.Search, say("Search", "খুঁজুন"), {}, enabled = false)
        DsSpinner(Modifier.padding(8.dp), label = say("Working", "কাজ চলছে"))
    }
}

@Composable
internal fun ChoiceGallery() = Page {
    DsLabel(say("Where does the water come from?", "পানি কোথা থেকে আসে?"), required = true)
    Column(Modifier.selectableGroup(), Arrangement.spacedBy(8.dp)) {
        DsOption(say("Spring", "ঝরনা"), true, {})
        DsOption(say("River", "নদী"), false, {}, supporting = say("Also canals", "খালও"))
        DsOption(say("Rain", "বৃষ্টি"), false, {}, enabled = false)
    }
    DsLabel(
        say("Which animals are there?", "কোন কোন পশু আছে?"),
        hint = say("Choose all that apply.", "যেগুলো আছে সব বেছে নিন।")
    )
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        DsOption(say("Cows", "গরু"), true, {}, kind = OptionKind.ANY)
        DsOption(say("Goats or sheep", "ছাগল বা ভেড়া"), false, {}, kind = OptionKind.ANY)
    }
    DsSwitch(
        say("Send photos only over Wi-Fi", "শুধু ওয়াই-ফাইতে ছবি পাঠান"),
        true,
        {},
        margin = 0.dp,
        supporting = say("Answers are always sent.", "উত্তর সব সময়ই পাঠানো হয়।")
    )
    DsSwitch(say("High visibility", "স্পষ্ট রং"), false, {}, margin = 0.dp)
}

@Composable
internal fun FieldGallery() = Page {
    DsSearchField(typed(""), say("Search households", "খানা খুঁজুন"))
    DsSearchField(typed("27"), say("Search households", "খানা খুঁজুন"))
    DsTextField(
        typed("Six", "ছয়"),
        say("People in the household", "খানায় কতজন মানুষ"),
        required = true,
        hint = say("Everyone who slept here last night.", "গত রাতে যাঁরা এখানে ঘুমিয়েছেন, সবাই।"),
        error = say("Write 40 or less.", "৪০ বা তার কম একটি সংখ্যা লিখুন।")
    )
    DsTextField(
        typed("12.5"),
        say("Land", "জমি"),
        required = false,
        suffix = say("decimals", "শতাংশ")
    )
    DsTextField(
        typed("The path is under water in July.", "জুলাই মাসে রাস্তা পানির নিচে থাকে।"),
        say("Note", "নোট"),
        lines = TextFieldLineLimits.MultiLine(3),
        limit = 40
    )
    DsTextField(typed("KX4-8TR-2WD"), say("Code", "কোড"), code = true)
    DsSecretField(typed("invented"), say("Password", "পাসওয়ার্ড"))
    DsTextField(typed("Closed", "বন্ধ"), say("Round", "পর্ব"), enabled = false)
}

@Composable
internal fun NoticeGallery() = Page {
    DsNotice(
        say("Paper forms can wait until tomorrow.", "কাগজের ফর্ম কাল পর্যন্ত থাকতে পারে।"),
        heading = say("A question for you", "আপনার জন্য একটি প্রশ্ন"),
        action = say("Open it", "খুলে দেখুন")
    )
    DsNotice(say("Everything has been sent.", "সব পাঠানো হয়েছে।"), tone = Tone.SUCCESS, onDismiss = {})
    DsNotice(
        say("Only a little room is left on this phone.", "এই ফোনে অল্প জায়গা বাকি আছে।"),
        tone = Tone.WARNING,
        heading = say("Storage is nearly full", "জায়গা প্রায় শেষ"),
        action = say("Free some room", "জায়গা খালি করুন")
    )
    DsNotice(say("This form could not be sent.", "ফর্মটি পাঠানো যায়নি।"), tone = Tone.ERROR)
    DsTiles(
        listOf(
            Tile(say("18", "১৮"), say("Answered", "উত্তর দেওয়া")),
            Tile(say("3", "৩"), say("Skipped", "বাদ")),
            Tile(say("2", "২"), say("Problems", "সমস্যা"), Tone.ERROR)
        )
    )
    DsProgress(say("Household list", "খানার তালিকা"), 0.4f, amount = say("12 of 30 MB", "৩০ এমবির ১২"))
    DsProgress(say("Preparing", "তৈরি হচ্ছে"), 1f, note = say("Keep the phone on.", "ফোন চালু রাখুন।"))
    DsCard(onClick = {}) {
        Column {
            Text(say("House 27", "বাড়ি ২৭"), style = DsType.titleS)
            Text(say("Ward 4, five people", "ওয়ার্ড ৪, পাঁচজন"), color = Ds.colours.muted, style = DsType.body)
        }
        DsStatus(RecordState.HEAD_OFFICE)
    }
    DsCard(quiet = true) { Text(say("A quiet card", "একটি শান্ত কার্ড"), style = DsType.body) }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        for (state in RecordState.entries) DsStatus(state, filled = true)
    }
    DsLoading(say("Opening the form…", "ফর্ম খোলা হচ্ছে…"))
}

@Composable
internal fun HomeGallery() {
    val scroll = rememberScrollState()
    DsScreen(
        {
            DsTopBar(
                say("Forms", "ফর্ম"),
                actions = {
                    DsIconButton(DsIcons.Lock, say("Lock", "তালা দিন"), {})
                    DsMenu(
                        listOf(
                            MenuItem(say("Look for new forms", "নতুন ফর্ম খুঁজুন"), DsIcons.Refresh) {},
                            MenuItem(say("Settings", "সেটিংস"), DsIcons.Settings) {},
                            MenuItem(say("Delete all drafts", "সব খসড়া মুছুন"), DsIcons.Delete, dangerous = true) {}
                        )
                    )
                },
                status = {
                    DsStatusButton(say("3 waiting to send", "৩টি পাঠানোর অপেক্ষায়"), {}, icon = DsIcons.Schedule)
                }
            )
        },
        scroll = scroll,
        bottomBar = {
            DsBottomBar(
                listOf(
                    Place(say("Forms", "ফর্ম"), DsIcons.Description),
                    Place(say("Drafts", "খসড়া"), DsIcons.EditNote),
                    Place(say("Outbox", "আউটবক্স"), DsIcons.Outbox, 3, say("3 waiting", "৩টি অপেক্ষায়")),
                    Place(say("More", "আরও"), DsIcons.MoreHoriz)
                ),
                0,
                {}
            )
        }
    ) {
        DsPage(scroll = scroll, gap = 0.dp) {
            DsCard(quiet = true, onClick = {}) {
                Column {
                    Text(say("Continue: Wells and water", "চালিয়ে যান: নলকূপ ও পানি"), style = DsType.titleS)
                    Text(
                        say("Draft from 09:20, house 27", "০৯:২০-এর খসড়া, বাড়ি ২৭"),
                        color = Ds.colours.muted,
                        style = DsType.body
                    )
                }
            }
            DsHeading(say("Your forms", "আপনার ফর্ম"), Modifier.padding(top = 24.dp), say("See all", "সব দেখুন"))
            val forms = listOf(
                say("Wells and water", "নলকূপ ও পানি") to say("Version 3, 3 sections", "সংস্করণ ৩, ৩টি অংশ"),
                say("School visit", "স্কুল পরিদর্শন") to say("Version 1", "সংস্করণ ১"),
                say("Household list", "খানার তালিকা") to say("Version 7", "সংস্করণ ৭")
            )
            for ((title, more) in forms) {
                DsRow(title, supporting = more, icon = DsIcons.Description, onClick = {}, margin = 0.dp)
                DsDivider(Modifier.padding(start = 40.dp))
            }
            DsRow(
                say("House 28", "বাড়ি ২৮"),
                Modifier.testTag("last"),
                margin = 0.dp,
                end = { DsStatus(RecordState.SENT) }
            )
        }
    }
}

@Composable
internal fun EmptyGallery() = DsScreen({ DsTopBar(say("Drafts", "খসড়া")) }) {
    DsPage {
        DsEmpty(
            say("No drafts", "কোনো খসড়া নেই"),
            text = say(
                "A form that you have started and not finished waits here.",
                "যে ফর্ম শুরু করেছেন কিন্তু শেষ করেননি, সেটা এখানে থাকে।"
            ),
            icon = DsIcons.EditNote,
            action = say("Choose a form", "ফর্ম বেছে নিন")
        )
    }
}

@Composable
internal fun QuestionGallery() = DsScreen(
    {
        DsTopBar(
            say("Wells and water", "নলকূপ ও পানি"),
            leave = Leave.CLOSE,
            leaveLabel = say("Save and close", "রেখে বন্ধ করুন"),
            subtitle = say("House 27", "বাড়ি ২৭"),
            actions = { DsMenu(emptyList()) }
        )
    },
    actions = {
        DsActionArea {
            DsButton(say("Previous", "আগের"), {}, icon = DsIcons.ArrowBack)
            DsButton(say("Next", "পরের"), {}, kind = ButtonKind.FILLED, trailing = DsIcons.ArrowForward)
        }
    }
) {
    DsPage {
        DsProgressLine(0.4f)
        DsLabel(
            say("How many people sleep here?", "এখানে কতজন মানুষ ঘুমান?"),
            required = true,
            hint = say("Children too.", "শিশুদেরও ধরুন।")
        )
        DsTextField(
            typed("45"),
            say("People", "মানুষ"),
            error = say("Write 40 or less.", "৪০ বা তার কম একটি সংখ্যা লিখুন।"),
            hideLabel = true
        )
    }
}

@Composable
internal fun PinGallery(confirm: Boolean) = DsScreen({ DsTopBar("") }) {
    DsPage {
        Column(Modifier.align(Alignment.CenterHorizontally), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(say("Enter your PIN", "আপনার পিন লিখুন"), Modifier.padding(bottom = 24.dp), style = DsType.title)
            DsPinPad(3, {}, {}, confirm = if (confirm) say("Open", "খুলুন") else null, wrong = confirm)
            DsButton(say("I forgot my PIN", "পিন ভুলে গেছি"), {}, Modifier.padding(top = 16.dp), ButtonKind.QUIET)
        }
    }
}

@Composable
internal fun SheetGallery() {
    HomeGallery()
    DsSheet(
        say("Sending", "পাঠানো"),
        {},
        actions = {
            DsButton(say("Pause", "থামান"), {}, icon = DsIcons.Pause)
            DsButton(say("Send now", "এখনই পাঠান"), {}, kind = ButtonKind.FILLED, icon = DsIcons.Send)
        }
    ) {
        DsTiles(
            listOf(
                Tile(say("3", "৩"), say("forms waiting", "ফর্ম অপেক্ষায়")),
                Tile(say("2", "২"), say("photos waiting", "ছবি অপেক্ষায়"))
            )
        )
        Text(
            say(
                "They are safe on this phone and go out as soon as the connection is steady.",
                "এগুলো এই ফোনে নিরাপদে আছে; সংযোগ স্থির হলেই চলে যাবে।"
            )
        )
    }
}

@Composable
internal fun DialogGallery() {
    HomeGallery()
    DsDialog(
        say("Delete this draft?", "খসড়াটি মুছবেন?"),
        say("Delete draft", "খসড়া মুছুন"),
        {},
        {},
        text = say("Its 12 answers will be gone from this phone.", "এর ১২টি উত্তর এই ফোন থেকে মুছে যাবে।"),
        dangerous = true
    )
}

@Composable
internal fun SnackbarGallery() {
    val state = remember { SnackbarHostState() }
    val (message, undo) = say("Draft deleted", "খসড়া মোছা হয়েছে") to say("Undo", "ফিরিয়ে আনুন")
    LaunchedEffect(Unit) { state.showSnackbar(message, undo) }
    DsScreen({ DsTopBar(say("Drafts", "খসড়া")) }, snackbars = state) {
        DsPage(gap = 0.dp) {
            repeat(4) { DsRow(say("House 2$it", "খানা"), margin = 0.dp, onClick = {}) }
        }
    }
}
