// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.ui.platform.LocalConfiguration

// Invented people, places and forms, in both languages.

/** 26 December 2026, 10:52 in Dhaka. */
internal const val NOW = 1_798_260_720_000L
internal const val MINUTE = 60_000L
internal const val HOUR = 60 * MINUTE
internal const val DAY = 24 * HOUR

@Composable
@ReadOnlyComposable
internal fun say(english: String, bangla: String): String =
    if (LocalConfiguration.current.locales[0].language == "bn") bangla else english

internal val WELLS = FormName("Wells and water", mapOf("bn" to "নলকূপ ও পানি"))
internal val VISITS = FormName("School visit", mapOf("bn" to "স্কুল পরিদর্শন"))
internal val HOUSES = FormName("Household list", mapOf("bn" to "খানার তালিকা"))
internal val SEALED = FormName("Women’s health", mapOf("bn" to "নারীর স্বাস্থ্য"))

@Composable
internal fun person() = say("Reba", "রেবা")

@Composable
internal fun site() = say("Riverbend Survey Office", "নদীর বাঁক জরিপ অফিস")

internal fun frame(
    sending: Sending = Sending(Connection.GOOD, lastSync = NOW - 12 * MINUTE),
    sendNow: SendNow = SendNow(),
    unread: Int = 0
) = Frame(sending, sendNow, unread)

internal val WAITING = Sending(
    Connection.OFFLINE,
    unsent = 3,
    drafts = 2,
    lastSync = NOW - 2 * HOUR
)

@Composable
internal fun drafts() = listOf(
    DraftItem("d1", say("Asim’s household", "আসিমের খানা"), WELLS, NOW - 9 * MINUTE),
    DraftItem("d2", say("Hilltop primary school", "টিলার প্রাথমিক স্কুল"), VISITS, NOW - DAY),
    DraftItem("d3", say("Well by the market", "বাজারের নলকূপ"), WELLS, NOW - 3 * DAY, correction = true)
)

/** So many that somebody looks for one by name. */
@Composable
internal fun manyDrafts() = drafts() + listOf(
    say("Ferry landing", "ফেরিঘাট"),
    say("Bridge school", "সেতুর পাশের স্কুল"),
    say("Minu’s household", "মিনুর খানা"),
    say("Old mill house", "পুরোনো কলঘর"),
    say("Kajol’s household", "কাজলের খানা"),
    say("Tultul’s household", "তুলতুলের খানা")
).mapIndexed { i, title -> DraftItem("m$i", title, HOUSES, NOW - (4 + i) * DAY) }

@Composable
internal fun corrections() = listOf(
    CorrectionItem(
        "r1",
        say("Kajol’s household", "কাজলের খানা"),
        WELLS,
        say(
            "You wrote that the well is 900 feet deep. Please ask again and correct it if it was a slip.",
            "নলকূপের গভীরতা ৯০০ ফুট লেখা আছে। আবার জিজ্ঞাসা করে ভুল হলে ঠিক করে দিন।"
        )
    ),
    CorrectionItem("r2", say("Bridge school", "সেতুর পাশের স্কুল"), VISITS, ""),
    CorrectionItem("r3", say("Tultul’s household", "তুলতুলের খানা"), HOUSES, "")
)

internal fun form(
    id: String,
    name: FormName,
    project: String = "p1",
    version: String = "3",
    open: Boolean = true,
    ready: Boolean = true,
    missing: Long = 0,
    lacksLargeFile: Boolean = false,
    endToEnd: Boolean = false,
    keys: KeyQuestion = KeyQuestion.NONE
) = FormItem(id, name, project, version, open, ready, missing, lacksLargeFile, endToEnd, keys, hasKeys = endToEnd)

internal val FORMS = listOf(
    form("wells", WELLS),
    form("visits", VISITS, version = "1"),
    form("houses", HOUSES, "p2", version = "7")
)

@Composable
internal fun projects() = mapOf(
    "p1" to say("Water in the river villages", "নদীর গ্রামের পানি"),
    "p2" to say("Yearly count", "বার্ষিক গণনা")
)

@Composable
internal fun home(warnings: Warnings = Warnings(), page: FormsPage = page()) =
    FormsState(person(), warnings, Loaded.Here(page))

@Composable
internal fun page() = FormsPage(
    forms = FORMS,
    projects = projects(),
    drafts = drafts(),
    corrections = corrections().take(1)
)

@Composable
internal fun records() = listOf(
    record("a", Stage.ATTENTION, say("Mokbul’s household", "মকবুলের খানা"), reason = "not_allowed"),
    record("b", Stage.WAITING, say("Asim’s household", "আসিমের খানা"), arrived = 1_250_000, size = 4_800_000)
        .copy(onTheWay = true),
    record("c", Stage.WAITING, say("Well by the ferry", "ফেরিঘাটের নলকূপ"), size = 310_000),
    record("d", Stage.SENT, say("Kajol’s household", "কাজলের খানা"), review = Review.HAS_ISSUES),
    record("e", Stage.SENT, say("Bridge school", "সেতুর পাশের স্কুল"), form = VISITS, review = Review.APPROVED),
    record("f", Stage.SENT, say("Tultul’s household", "তুলতুলের খানা")),
    record("g", Stage.SENT, say("Old mill house", "পুরোনো কলঘর"), review = Review.REJECTED),
    record("h", Stage.SENT, say("Minu’s household", "মিনুর খানা"), review = Review.HAS_ISSUES).copy(corrected = true)
)

/** The page that shows these records, sorted as the app sorts them. */
internal fun outbox(records: List<RecordItem>, unseen: Int = 0) =
    OutboxPage(records.at(Stage.ATTENTION), records.at(Stage.WAITING), records.at(Stage.SENT), unseen = unseen)

internal fun record(
    id: String,
    stage: Stage,
    title: String,
    form: FormName? = WELLS,
    reason: String = "",
    arrived: Long = 0,
    size: Long = 0,
    review: Review = Review.NONE
) = RecordItem(
    id,
    title,
    form,
    stage,
    finishedAt = NOW - 9 * HOUR + (id[0] - 'a') * 7 * MINUTE,
    sentAt = if (stage == Stage.SENT) NOW - 5 * HOUR - (id[0] - 'a') * 10 * MINUTE else 0,
    reason = reason,
    arrived = arrived,
    size = size,
    review = review
)
