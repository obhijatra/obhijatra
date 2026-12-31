// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

/** Counts, totals, averages and shares of a repeat, when entries come and go. */
class TotalsTest {
    private fun rule(name: String, calculation: String, type: String = "string") =
        bind(name, "type=\"$type\" calculate=\"$calculation\"")

    private suspend fun FormSession.plots() = find("/data/plot") as RepeatNode

    private suspend fun FormSession.area(plot: Int, area: Double) =
        answer("/data/plot[$plot]/area", Answer.Number(area))

    private suspend fun FormSession.written(vararg names: String): List<String?> =
        Regex(names.joinToString("|") { "<$it>([^<]*)" }).findAll(finished().xml)
            .map { found -> found.groupValues.drop(1).first(String::isNotEmpty) }.toList()

    /** Plots with an area and, in a group, a harvest. [first] is what stands in both of a new entry. */
    private suspend fun farm(first: String): FormDefinition {
        fun plot(mark: String) = "<plot$mark><area>$first</area><share/><crop><harvest>$first</harvest></crop></plot>"
        val crop = "<group ref=\"/data/plot/crop\"><label>Crop</label>${input("plot/crop/harvest")}</group>"
        return SmallForm.load(
            SmallForm.xml(
                plot(" jr:template=\"\"") + plot("") + "<a/><twice/><n/><all/><mean/><kilos/>",
                input("a") + input("twice") + repeat("plot", input("plot/area") + crop),
                bind("a", "type=\"int\"") + rule("twice", "/data/a * 2", "int") +
                    bind("plot/area", "type=\"decimal\"") + bind("plot/crop/harvest", "type=\"int\"") +
                    rule("plot/share", "round(../area div /data/all, 2)") + rule("n", "count(/data/plot)") +
                    rule("all", "sum(/data/plot/area)") + rule("mean", "round(/data/all div /data/n, 1)") +
                    rule("kilos", "sum(/data/plot/crop/harvest)")
            )
        )
    }

    private val totals = arrayOf("share", "n", "all", "mean", "kilos")

    @Test
    fun whatIsTakenOutCountsNoMore() = runBlocking<Unit> {
        farm("").open().use { session ->
            session.addEntry(session.plots().id)
            session.addEntry(session.plots().id)
            for ((i, area) in listOf(30.0, 90.0, 5000.0).withIndex()) {
                session.area(i + 1, area)
                session.answer("/data/plot[${i + 1}]/crop/harvest", Answer.Number(i + 1.0))
            }
            val removal = session.removeEntry(session.plots().entries[2].id).removal
            assertEquals(listOf("0.25", "0.75", "2", "120", "60", "3"), session.written(*totals))
            session.putBack(removal)
            assertEquals(listOf("0.01", "0.02", "0.98", "3", "5120", "1706.7", "6"), session.written(*totals))
            repeat(2) { session.removeEntry(session.plots().entries[1].id) }
            assertEquals(listOf("1", "1", "30", "30", "1"), session.written(*totals))
        }
    }

    @Test
    fun whatStandsInANewEntryCountsAtOnce() = runBlocking<Unit> {
        farm("10").open().use { session ->
            session.addEntry(session.plots().id)
            assertEquals(listOf("0.5", "0.5", "2", "20", "10", "20"), session.written(*totals))
        }
    }

    /** What has nothing to do with the plots stays as the person has put it right. */
    @Test
    fun anAnswerInThePlaceOfACalculationStays() = runBlocking<Unit> {
        farm("").open().use { session ->
            session.answer("a", Answer.Number(2.0))
            session.answer("twice", Answer.Number(5.0))
            session.addEntry(session.plots().id)
            session.removeEntry(session.plots().entries[1].id)
            assertEquals("5", session.question("twice").written)
        }
    }

    @Test
    fun aHouseholdTakesItsPeopleWithIt() = runBlocking<Unit> {
        fun household(mark: String) = "<hh$mark><p$mark><age/></p><p><age/></p><sum/></hh>"
        val form = SmallForm.load(
            SmallForm.xml(
                household(" jr:template=\"\"") + household("").replaceFirst("<p><age/></p>", "") + "<years/><most/>",
                repeat("hh", repeat("hh/p", input("hh/p/age"))),
                bind("hh/p/age", "type=\"int\"") + rule("hh/sum", "sum(../p/age)") +
                    rule("years", "sum(/data/hh/p/age)") + rule("most", "max(/data/hh/sum)")
            )
        )
        form.open().use { session ->
            session.addEntry((session.find("/data/hh") as RepeatNode).id)
            session.answer("/data/hh[1]/p[1]/age", Answer.Number(30.0))
            session.answer("/data/hh[2]/p[1]/age", Answer.Number(40.0))
            session.addEntry((session.find("/data/hh[1]/p") as RepeatNode).id)
            session.answer("/data/hh[1]/p[2]/age", Answer.Number(20.0))
            assertEquals(listOf("50", "40", "90", "50"), session.written("sum", "years", "most"))
            session.removeEntry((session.find("/data/hh[1]") ?: error("no household")).id)
            assertEquals(listOf("40", "40", "40"), session.written("sum", "years", "most"))
        }
    }
}
