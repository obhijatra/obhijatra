// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.annotation.SuppressLint
import android.content.Context
import android.icu.text.DateFormat
import android.icu.text.ListFormatter
import android.icu.text.MeasureFormat
import android.icu.text.MessageFormat
import android.icu.text.NumberFormat
import android.icu.text.RelativeDateTimeFormatter
import android.icu.text.RelativeDateTimeFormatter.RelativeDateTimeUnit
import android.icu.text.SimpleDateFormat
import android.icu.util.Measure
import android.icu.util.MeasureUnit
import android.icu.util.ULocale
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import java.time.LocalDate
import java.time.LocalTime
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.ConcurrentHashMap
import kotlin.math.abs
import kotlin.math.roundToLong
import kotlin.math.sign

/** How much of a date is written. */
enum class DateStyle(internal val skeleton: String) {
    /** 26 December 2026 */
    LONG("dMMMMy"),

    /** 26 Dec 2026 */
    SHORT("dMMMy"),

    /** 26 Dec, for lists where the year is plain */
    DAY("dMMM"),

    /** December 2026 */
    MONTH("MMMMy"),

    /** Saturday 26 December 2026 */
    FULL("EEEEdMMMMy")
}

/** The numbers, dates and lists of the language that this context shows. */
val Context.formats: Formats
    get() = Formats.of(shownLocale(resources.configuration))

@Composable
@ReadOnlyComposable
fun formats(): Formats {
    // Read for its own sake: a change of language must draw the text again.
    LocalConfiguration.current
    return LocalContext.current.formats
}

/**
 * Numbers, dates and lists as people write them in one language. ICU's own objects take far longer to make than
 * to use, so there is one instance for each language, kept for good; any thread may use it.
 */
class Formats private constructor(locale: Locale) {
    private val locale = ULocale.forLocale(locale)
    private val bengaliDigits = locale == BN_BD
    private val numbers = NumberFormat.getInstance(this.locale)
    private val percents = NumberFormat.getPercentInstance(this.locale)
    private val times = inUtc("HH:mm")
    private val dates = HashMap<DateStyle, DateFormat>()
    private val relative = RelativeDateTimeFormatter.getInstance(this.locale)
    private val lists = ListFormatter.getInstance(this.locale)
    private val sizes = HashMap<Pair<MeasureFormat.FormatWidth, Int>, MeasureFormat>()
    private val messages = HashMap<String, MessageFormat>()

    /** 1,234,567.5 · ১২,৩৪,৫৬৭.৫, with three decimals at most. */
    @Synchronized
    fun number(n: Number): String = numbers.format(n)

    /** Takes a share from 0 to 1 and shows whole per cent. */
    @Synchronized
    fun percent(share: Double): String = percents.format(share)

    /** The day in the phone's own time zone. */
    @Synchronized
    fun date(at: Long, style: DateStyle = DateStyle.LONG): String = day(here(at), style)

    @Synchronized
    fun date(day: LocalDate, style: DateStyle = DateStyle.LONG): String = day(Date(day.toEpochDay() * DAY), style)

    /** 10:42 · ১০:৪২, on the 24-hour clock. */
    @Synchronized
    fun time(at: Long): String = times.format(here(at))

    fun time(time: LocalTime): String = digits("%02d:%02d".format(Locale.ROOT, time.hour, time.minute))

    /** 26 December 2026, 10:42 */
    fun dateTime(at: Long, style: DateStyle = DateStyle.LONG): String = "${date(at, style)}, ${time(at)}"

    /** "3 minutes ago", "yesterday"; after a week it is the date, because "23 days ago" makes people count. */
    @Synchronized
    fun ago(at: Long, now: Long = System.currentTimeMillis()): String {
        val gap = at - now
        val size = abs(gap)
        if (size < 45_000) return ago(0, RelativeDateTimeUnit.SECOND)
        // Days are counted by the calendar: 23:50 last night was yesterday, not "10 hours ago" at breakfast.
        val days = Math.floorDiv(here(at).time, DAY) - Math.floorDiv(here(now).time, DAY)
        if (abs(days) >= 7) return date(at, DateStyle.SHORT)
        if (days != 0L && size >= 6 * HOUR) return ago(days, RelativeDateTimeUnit.DAY)
        val (unit, length) = if (size < HOUR - MINUTE / 2) {
            RelativeDateTimeUnit.MINUTE to MINUTE
        } else {
            RelativeDateTimeUnit.HOUR to HOUR
        }
        val count = (gap.toDouble() / length).roundToLong().takeIf { it != 0L } ?: gap.sign.toLong()
        return ago(count, unit)
    }

    /** 640 bytes, 84 kB, 12.3 MB. Counts in thousands, as phones do. */
    @Synchronized
    fun bytes(bytes: Long): String {
        var size = bytes.toDouble()
        var i = 0
        // 999.95 would be rounded up to "1,000 kB".
        while (size >= (if (i == 0) 1000.0 else 999.95) && i < SIZES.lastIndex) {
            size /= 1000
            i++
        }
        val width = if (i == 0) MeasureFormat.FormatWidth.WIDE else MeasureFormat.FormatWidth.SHORT
        val decimals = if (i < 2 || size >= 100) 0 else 1
        val format = sizes.getOrPut(width to decimals) {
            val number = NumberFormat.getInstance(locale).apply { maximumFractionDigits = decimals }
            MeasureFormat.getInstance(locale, width, number)
        }
        return format.formatMeasures(Measure(size, SIZES[i]))
    }

    /** Time that runs or is left, as on a clock: 0:05, 12:30, 1:02:03. */
    fun clock(milliseconds: Long): String {
        val seconds = milliseconds.coerceAtLeast(0) / 1000
        val end = "%02d:%02d".format(Locale.ROOT, seconds / 60 % 60, seconds % 60)
        return digits(if (seconds < 3600) end.removePrefix("0") else "${seconds / 3600}:$end")
    }

    /** "a, b and c" */
    @Synchronized
    fun list(items: Collection<String>): String = if (items.isEmpty()) "" else lists.format(items)

    /** Shows the digits of a text such as "01/12/2026" in the reader's digits, without grouping. */
    fun digits(text: String): String = if (bengaliDigits) shift(text, '0'..'9', BENGALI_ZERO - '0') else text

    /** Fills in an ICU message. Names without a value stay as they are: {name}. */
    internal fun message(pattern: String, values: Map<String, Any>): String {
        if ('{' !in pattern && "''" !in pattern) return pattern
        return synchronized(this) { messages.getOrPut(pattern) { MessageFormat(pattern, locale) }.format(values) }
    }

    private fun ago(count: Long, unit: RelativeDateTimeUnit): String = // Android misspells the Bangla word for hour.
        relative.format(count.toDouble(), unit).replace("ঘন্টা", "ঘণ্টা")

    private fun day(day: Date, style: DateStyle): String = dates.getOrPut(style) {
        // The order comes from the language; commas between the parts are not used in either.
        val usual = DateFormat.getPatternInstance(style.skeleton, locale) as SimpleDateFormat
        inUtc(usual.toPattern().replace(",", ""))
    }.format(day)

    @SuppressLint("SimpleDateFormat") // It is given a language, only not one that Lint recognises.
    private fun inUtc(pattern: String): DateFormat =
        SimpleDateFormat(pattern, locale).apply { timeZone = android.icu.util.TimeZone.GMT_ZONE }

    /** The moment whose UTC time reads like the phone's own time at [at]; the phone may have travelled since. */
    private fun here(at: Long) = Date(at + TimeZone.getDefault().getOffset(at))

    companion object {
        private const val MINUTE = 60_000L
        private const val HOUR = 60 * MINUTE
        private const val DAY = 24 * HOUR
        private const val BENGALI_ZERO = '০'
        private val SIZES =
            listOf(MeasureUnit.BYTE, MeasureUnit.KILOBYTE, MeasureUnit.MEGABYTE, MeasureUnit.GIGABYTE)
        private val made = ConcurrentHashMap<Locale, Formats>()

        internal fun of(locale: Locale): Formats = made.getOrPut(locale) { Formats(locale) }

        /** Turns typed Bangla digits into 0-9, so that ১২ and 12 are the same answer. */
        fun plainDigits(text: String): String = shift(text, BENGALI_ZERO..'৯', '0' - BENGALI_ZERO)

        private fun shift(text: String, digits: CharRange, by: Int) =
            String(CharArray(text.length) { if (text[it] in digits) text[it] + by else text[it] })
    }
}
