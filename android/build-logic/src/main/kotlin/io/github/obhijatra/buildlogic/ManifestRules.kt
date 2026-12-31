// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.ByteArrayOutputStream
import java.io.StringReader
import javax.xml.XMLConstants
import javax.xml.parsers.DocumentBuilderFactory
import org.w3c.dom.Document
import org.w3c.dom.Element
import org.w3c.dom.NodeList
import org.xml.sax.ErrorHandler
import org.xml.sax.InputSource
import org.xml.sax.SAXParseException

/**
 * The manifest rules (Wave 1 step 2c; IC-117, IC-114, test plan SE-02), kept apart from Gradle so the unit tests
 * can call them. They read one app build variant's merged AndroidManifest.xml (the file that describes the app to
 * the phone) and list every problem; no problem stops the others:
 * - M0: no element under `<manifest>` may sit in an XML namespace, because Android may still read it by its
 *   local name while a namespace-blind check would skip it;
 * - M1: the components other apps can start or call (exported) are exactly the rows of
 *   docs/security/exported-components.md for this module and build type, in both directions;
 * - M1a: `android:exported`, when present, is exactly `true` or `false`;
 * - M2: every activity sets `android:taskAffinity=""`, so another app cannot slip its screens into ours;
 * - M3: only the debug build type may be debuggable, and only with a test suffix on its application ID;
 * - M4: only the benchmark build type may carry a `<profileable>` element, and only with the .benchmark suffix;
 * - M5: the app never asks for a large heap (`android:largeHeap`, any value);
 * - M6: the app does not request the internet permission unless its module is named in [INTERNET_MODULES].
 *
 * Every problem starts with "<module> <build type>"; CI greps the exact texts.
 */
object ManifestRules {
    const val CODE = "OBHIJATRA_MANIFEST_RULES"
    const val ANDROID_NS = "http://schemas.android.com/apk/res/android"

    /**
     * Build types that may be debuggable (SE-02). A future .testlab build type that must be debuggable is added here,
     * in a protected change.
     */
    val DEBUGGABLE_BUILD_TYPES = setOf("debug")

    /** A debuggable build's application ID must end in one of these: only suffixed IDs are test builds (0.9). */
    val DEBUGGABLE_ID_SUFFIXES = listOf(".debug", ".testlab")

    /** Build types that may carry a `<profileable>` element (step 5's benchmark build). */
    val PROFILEABLE_BUILD_TYPES = setOf("benchmark")

    /** A profileable build's application ID must end in one of these (critique 0.9). */
    val PROFILEABLE_ID_SUFFIXES = listOf(".benchmark")

    /** Modules whose app may request android.permission.INTERNET (M6); empty until the network module exists. */
    val INTERNET_MODULES: Set<String> = emptySet()

    /** The five kinds of component that another app can reach, as their manifest element names. */
    internal val KINDS = listOf("activity", "activity-alias", "service", "receiver", "provider")

    /** A component's own permission attributes, in the order the Permissions cell lists them. */
    internal val PERMISSION_ATTRIBUTES = listOf("permission", "readPermission", "writePermission")

    /** The list's path from the repository root, as problems name it. */
    internal const val LIST_PATH = "docs/security/exported-components.md"

    private const val INTERNET = "android.permission.INTERNET"

    /** Android reads uses-permission-sdk-m as another name for uses-permission-sdk-23. */
    private val PERMISSION_REQUESTS = listOf("uses-permission", "uses-permission-sdk-23", "uses-permission-sdk-m")

    /** The aapt2 switch that writes android:debuggable="true" into the APK's own manifest (critique 0.2). */
    private const val DEBUG_MODE = "--debug-mode"

    /** Everything the rules need to know about one app build variant, besides its merged manifest. */
    data class Variant(
        /** The module's folder from the repository root, such as "android/app". */
        val module: String,
        /** The build type's name, such as "debug". */
        val buildType: String,
        /** The module's namespace, used to expand relative component names, such as "io.github.obhijatra.app". */
        val namespace: String,
        /** The variant's application ID, such as "io.github.obhijatra.app.debug". */
        val applicationId: String,
        /** Whether the build type makes the variant debuggable (the Android Gradle Plugin's variant.debuggable). */
        val debuggable: Boolean,
        /** Extra arguments the build passes to aapt2, the tool that links the app's resources and manifest. */
        val aaptParameters: List<String>
    )

    /**
     * What the rules found: every [problems] line (empty means the variant passes) and every exported row found
     * in the merged manifest, as paste-ready table rows for the list (this build type, and "?" as the reason).
     */
    data class Result(val problems: List<String>, val rowsFound: List<String>)

    /**
     * Reads the merged manifest text and checks it against [list]. Never throws for a bad manifest: a parse error
     * is a problem ("cannot read the merged manifest: ...").
     */
    fun check(manifestXml: String, list: ExportedList, variant: Variant): Result {
        val prefix = "${variant.module} ${variant.buildType}"
        val document = try {
            read(manifestXml)
        } catch (e: Exception) {
            return Result(listOf("$prefix: cannot read the merged manifest: ${describe(e)}"), emptyList())
        }
        val root = document.documentElement
        if (root.namespaceURI != null || root.localName != "manifest") {
            val problem = "$prefix: cannot read the merged manifest: its root element is <${root.nodeName}>, " +
                "not <manifest>"
            return Result(listOf(problem), emptyList())
        }
        val problems = mutableListOf<String>()
        problems += namespaceProblems(root, prefix)

        val found = mutableListOf<ExportedRow>()
        for (kind in KINDS) {
            for (element in document.named(kind)) {
                val name = className(element.getAttributeNS(ANDROID_NS, "name"), variant.namespace)
                val hasExported = element.hasAttributeNS(ANDROID_NS, "exported")
                val exported = element.getAttributeNS(ANDROID_NS, "exported")
                if (hasExported && exported != "true" && exported != "false") {
                    problems += "$prefix: $kind $name has android:exported=\"$exported\", which is not exactly " +
                        "true or false"
                }
                val filters = element.named("intent-filter")
                val isExported = if (hasExported) exported == "true" else kind != "provider" && filters.isNotEmpty()
                if (isExported) found += exportedRows(kind, name, element, filters, variant)
            }
        }
        val foundRows = found.distinctBy { it.key() }
        val listed = list.rowsFor(variant.module, variant.buildType)
        val listedKeys = listed.map { it.key() }.toSet()
        val foundKeys = foundRows.map { it.key() }.toSet()
        for (row in foundRows.filter { it.key() !in listedKeys }.sortedBy { it.markdown() }) {
            problems += "$prefix: ${row.kind} ${row.component} is exported but not listed in $LIST_PATH: " +
                row.markdown()
        }
        for (row in listed.filter { it.key() !in foundKeys }) {
            problems += "$prefix: $LIST_PATH lists ${row.kind} ${row.component} (${row.filterText()}), but the " +
                "merged manifest does not export it"
        }

        for (activity in document.named("activity")) {
            val affinitySet = activity.hasAttributeNS(ANDROID_NS, "taskAffinity") &&
                activity.getAttributeNS(ANDROID_NS, "taskAffinity") == ""
            if (!affinitySet) {
                val name = className(activity.getAttributeNS(ANDROID_NS, "name"), variant.namespace)
                problems += "$prefix: activity $name does not set android:taskAffinity=\"\" (IC-117)"
            }
        }

        val applications = document.named("application")
        problems += debuggableProblems(applications, variant, prefix)
        problems += profileableProblems(document, variant, prefix)
        if (applications.any { it.hasAttributeNS(ANDROID_NS, "largeHeap") }) {
            problems += "$prefix sets android:largeHeap (ADR-18 D20; IC-96)"
        }
        val requestsInternet = PERMISSION_REQUESTS.flatMap { document.named(it) }
            .any { it.getAttributeNS(ANDROID_NS, "name").trim() == INTERNET }
        if (requestsInternet && variant.module !in INTERNET_MODULES) {
            problems += "$prefix requests $INTERNET; only a module named in ManifestRules.INTERNET_MODULES may (IC-114)"
        }
        return Result(problems.distinct(), foundRows.map { it.markdown() }.distinct().sorted())
    }

    /** M0: every element under the root that sits in an XML namespace, once per namespace and name. */
    private fun namespaceProblems(root: Element, prefix: String): List<String> =
        root.getElementsByTagNameNS("*", "*").elements()
            .filter { it.namespaceURI != null }
            .map { "$prefix: element ${it.namespaceURI}:${it.localName} is in a namespace the rules do not read" }
            .distinct()

    /** One row per intent filter of an exported component, or one row with no filter if it has none. */
    private fun exportedRows(
        kind: String,
        name: String,
        element: Element,
        filters: List<Element>,
        variant: Variant
    ): List<ExportedRow> {
        val permissions = PERMISSION_ATTRIBUTES.filter { element.hasAttributeNS(ANDROID_NS, it) }
            .joinToString(" ") { "$it=${ExportedCells.encode(element.getAttributeNS(ANDROID_NS, it))}" }
            .ifEmpty { ExportedCells.NONE }

        fun row(actions: List<String>, categories: List<String>, data: List<String>) = ExportedRow(
            module = variant.module,
            buildTypes = setOf(variant.buildType),
            kind = kind,
            component = name,
            permissions = permissions,
            actions = actions,
            categories = categories,
            data = data,
            why = "?",
            lineNumber = 0
        )
        if (filters.isEmpty()) return listOf(row(emptyList(), emptyList(), emptyList()))
        return filters.map { filter ->
            row(
                filter.androidNames("action"),
                filter.androidNames("category"),
                filter.named("data").map { data ->
                    val attributes = data.attributes
                    val pairs = (0 until attributes.length).map { attributes.item(it) }
                        .filter { it.namespaceURI == ANDROID_NS }
                        .map { it.localName to it.nodeValue }
                    ExportedCells.dataElement(pairs)
                }.distinct().sorted()
            )
        }
    }

    /** M3: only the debug build type may be debuggable, through the build type, the manifest or aapt2. */
    private fun debuggableProblems(applications: List<Element>, variant: Variant, prefix: String): List<String> {
        val values = applications.filter { it.hasAttributeNS(ANDROID_NS, "debuggable") }
            .map { it.getAttributeNS(ANDROID_NS, "debuggable") }
        // aapt2 reads " TRUE ", "True" and resource references as true, so only an exact "false" is off.
        val manifestValue = values.firstOrNull { it != "false" } ?: values.firstOrNull() ?: "absent"
        val debuggable = variant.debuggable || values.any { it != "false" }
        val debugMode = DEBUG_MODE in variant.aaptParameters
        val debugTypes = DEBUGGABLE_BUILD_TYPES.sorted().joinToString(", ")
        val problems = mutableListOf<String>()
        if (debuggable && variant.buildType !in DEBUGGABLE_BUILD_TYPES) {
            problems += "$prefix is debuggable (build type setting: ${variant.debuggable}; merged manifest: " +
                "$manifestValue); only $debugTypes may be (SE-02)"
        }
        if (debugMode && variant.buildType !in DEBUGGABLE_BUILD_TYPES) {
            problems += "$prefix passes aapt2 $DEBUG_MODE; only $debugTypes may be debuggable (SE-02)"
        }
        // aapt2's --debug-mode makes the app debuggable on its own, so the test suffix is needed then too.
        if ((debuggable || debugMode) && DEBUGGABLE_ID_SUFFIXES.none { variant.applicationId.endsWith(it) }) {
            problems += "$prefix is debuggable but its application ID ${variant.applicationId} has no test suffix " +
                "(${DEBUGGABLE_ID_SUFFIXES.joinToString(", ")}) (SE-02)"
        }
        return problems
    }

    /** M4: a `<profileable>` element anywhere is allowed only in a benchmark build with the .benchmark suffix. */
    private fun profileableProblems(document: Document, variant: Variant, prefix: String): List<String> {
        if (document.named("profileable").isEmpty()) return emptyList()
        val problems = mutableListOf<String>()
        if (variant.buildType !in PROFILEABLE_BUILD_TYPES) {
            problems += "$prefix has a <profileable> element; only " +
                "${PROFILEABLE_BUILD_TYPES.sorted().joinToString(", ")} may (SE-02)"
        }
        if (PROFILEABLE_ID_SUFFIXES.none { variant.applicationId.endsWith(it) }) {
            problems += "$prefix has a <profileable> element but its application ID ${variant.applicationId} has no " +
                "${PROFILEABLE_ID_SUFFIXES.joinToString(", ")} suffix (SE-02)"
        }
        return problems
    }

    /**
     * Parses [xml] with the JDK's own DOM parser: namespace-aware, no DOCTYPE (so no entities and no outside
     * files), secure processing on, no XInclude. Any error is thrown for [check] to report.
     */
    private fun read(xml: String): Document {
        val factory = DocumentBuilderFactory.newDefaultInstance()
        factory.isNamespaceAware = true
        factory.setFeature("http://apache.org/xml/features/disallow-doctype-decl", true)
        factory.setFeature(XMLConstants.FEATURE_SECURE_PROCESSING, true)
        factory.setAttribute(XMLConstants.ACCESS_EXTERNAL_DTD, "")
        factory.setAttribute(XMLConstants.ACCESS_EXTERNAL_SCHEMA, "")
        factory.isExpandEntityReferences = false
        factory.isXIncludeAware = false
        val builder = factory.newDocumentBuilder()
        // The default handler prints parse errors to the console as well; the problem line is enough.
        builder.setErrorHandler(
            object : ErrorHandler {
                override fun warning(exception: SAXParseException) = Unit

                override fun error(exception: SAXParseException): Unit = throw exception

                override fun fatalError(exception: SAXParseException): Unit = throw exception
            }
        )
        return builder.parse(InputSource(StringReader(xml)))
    }

    private fun describe(e: Exception): String {
        val where = (e as? SAXParseException)?.let { " (line ${it.lineNumber}, column ${it.columnNumber})" }
        return (e.message ?: e.javaClass.simpleName) + where.orEmpty()
    }

    /** Android's rule: ".Foo" and a name with no dot belong to the namespace; any other name is already full. */
    private fun className(name: String, namespace: String): String = when {
        name.startsWith(".") -> namespace + name
        name.isNotEmpty() && '.' !in name -> "$namespace.$name"
        else -> name
    }

    /** Every element below this node with this local name, in any namespace or none (critique 0.12). */
    private fun Document.named(localName: String): List<Element> = getElementsByTagNameNS("*", localName).elements()

    private fun Element.named(localName: String): List<Element> = getElementsByTagNameNS("*", localName).elements()

    /** The android:name of every element below this one with this local name, without repeats, sorted. */
    private fun Element.androidNames(localName: String): List<String> =
        named(localName).map { it.getAttributeNS(ANDROID_NS, "name") }.distinct().sorted()

    private fun NodeList.elements(): List<Element> = (0 until length).map { item(it) as Element }
}

/**
 * One row of docs/security/exported-components.md: a component of one module that other apps may start or call
 * (exported), with one of its intent filters (the kinds of request it answers), and the build types it applies to.
 *
 * [buildTypes] is null for "all". [permissions] and each [data] entry hold their table-cell form ("-" or
 * `name=value` words, values escaped with %XX); [component], [actions] and [categories] hold plain values.
 * [lineNumber] is the row's line in the file (0 for a row found in a manifest).
 */
data class ExportedRow(
    val module: String,
    val buildTypes: Set<String>?,
    val kind: String,
    val component: String,
    val permissions: String,
    val actions: List<String>,
    val categories: List<String>,
    val data: List<String>,
    val why: String,
    val lineNumber: Int
) {
    /**
     * What a row is compared by, inside one module: kind, component, permissions and one intent filter's actions,
     * categories and data (each sorted), as the table cells "kind | component | permissions | actions |
     * categories | data".
     */
    fun key(): String = listOf(
        kind,
        ExportedCells.encode(component),
        permissions,
        ExportedCells.values(actions),
        ExportedCells.values(categories),
        ExportedCells.data(data)
    ).joinToString(" | ")

    /** The row as a line of the table. */
    internal fun markdown(): String {
        val types = buildTypes?.sorted()?.joinToString(", ") ?: "all"
        return "| $module | $types | ${key()} | $why |"
    }

    /** The row's filter, for the problem that names a listed row the manifest does not export. */
    internal fun filterText(): String =
        "line $lineNumber: permissions $permissions; actions ${ExportedCells.values(actions)}; " +
            "categories ${ExportedCells.values(categories)}; data ${ExportedCells.data(data)}"
}

/**
 * The parsed docs/security/exported-components.md: the rows between its begin and end markers. A row belongs to
 * one module folder (such as "android/app"), so another build's ":app" never uses it.
 */
class ExportedList(val rows: List<ExportedRow>) {
    /** The rows that apply to this module folder and build type. */
    fun rowsFor(module: String, buildType: String): List<ExportedRow> =
        rows.filter { it.module == module && (it.buildTypes == null || buildType in it.buildTypes) }

    companion object {
        private const val BEGIN = "<!-- exported-components:begin -->"
        private const val END = "<!-- exported-components:end -->"
        private const val HEADER =
            "| Module | Build types | Kind | Component | Permissions | Actions | Categories | Data | Why |"
        private const val CELLS = 9
        private val MODULE = Regex("[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*")
        private val BUILD_TYPE = Regex("[a-z][A-Za-z0-9]*")
        private val SEPARATOR_CELL = Regex(":?-+:?")
        private val ATTRIBUTE_NAME = Regex("[A-Za-z][A-Za-z0-9]*")
        private val WHITESPACE = Regex("\\s+")

        /** Characters a row may not hold anywhere: a web page could hide text or move cell borders with them. */
        private const val NEVER_IN_A_ROW = "\\<>&"

        /** Parses the file text (design 5.3). Throws IllegalArgumentException("line N: ...") on any format error. */
        fun parse(text: String): ExportedList {
            val lines = text.split("\n").map { it.removeSuffix("\r") }
            // The last line's number: a final line break does not start another line.
            val lastLine = if (lines.size > 1 && lines.last().isEmpty()) lines.size - 1 else lines.size
            val begins = lines.indices.filter { lines[it].trim() == BEGIN }
            val ends = lines.indices.filter { lines[it].trim() == END }
            if (begins.isEmpty()) fail(lastLine, "reached the end of the file without a $BEGIN line")
            if (begins.size > 1) fail(begins[1] + 1, "a second $BEGIN line; there must be exactly one")
            if (ends.isEmpty()) fail(lastLine, "reached the end of the file without a $END line")
            if (ends.size > 1) fail(ends[1] + 1, "a second $END line; there must be exactly one")
            val begin = begins.single()
            val end = ends.single()
            if (end < begin) fail(end + 1, "the $END line comes before the $BEGIN line")
            val header = begin + 1
            val separator = begin + 2
            if (header >= end || lines[header].trim() != HEADER) {
                fail(header + 1, "the table must start with the header line \"$HEADER\"")
            }
            if (separator >= end || !isSeparator(lines[separator])) {
                fail(separator + 1, "the second table line must be the separator |---|---|...| with $CELLS cells")
            }
            val rows = (separator + 1 until end).map { row(lines[it], it + 1) }
            for ((index, row) in rows.withIndex()) {
                val earlier = rows.take(index).firstOrNull {
                    it.module == row.module && it.key() == row.key() && overlap(it.buildTypes, row.buildTypes)
                }
                if (earlier != null) {
                    fail(
                        row.lineNumber,
                        "the same module, kind, component, permissions and filter as line ${earlier.lineNumber}, " +
                            "for an overlapping build type"
                    )
                }
            }
            return ExportedList(rows)
        }

        private fun isSeparator(line: String): Boolean {
            val trimmed = line.trim()
            if (trimmed.length < 2 || !trimmed.startsWith("|") || !trimmed.endsWith("|")) return false
            val cells = trimmed.substring(1, trimmed.length - 1).split("|").map { it.trim() }
            return cells.size == CELLS && cells.all { SEPARATOR_CELL.matches(it) }
        }

        private fun row(text: String, number: Int): ExportedRow {
            val line = text.trim()
            if (line.length < 2 || !line.startsWith("|") || !line.endsWith("|")) {
                fail(number, "only table rows (| ... |) may stand between the markers")
            }
            NEVER_IN_A_ROW.firstOrNull { it in line }?.let {
                fail(number, "a row may not hold '$it'; write it as ${ExportedCells.encode(it.toString())}")
            }
            val cells = line.substring(1, line.length - 1).split("|").map { it.trim() }
            if (cells.size != CELLS) fail(number, "a row needs $CELLS cells, found ${cells.size}")
            val module = cells[0]
            if (!MODULE.matches(module)) {
                fail(number, "the Module cell \"$module\" is not a folder from the repository root (android/app)")
            }
            val kind = cells[2]
            if (kind !in ManifestRules.KINDS) {
                fail(number, "the Kind cell \"$kind\" is not one of ${ManifestRules.KINDS.joinToString(", ")}")
            }
            val component = ExportedCells.decode(cells[3], number, "Component")
            if ('.' !in component) fail(number, "the Component cell \"${cells[3]}\" is not a full class name")
            val why = cells[8]
            if (why.isEmpty() || why == "?") fail(number, "the Why cell must give the reason, not \"$why\"")
            return ExportedRow(
                module = module,
                buildTypes = buildTypes(cells[1], number),
                kind = kind,
                component = component,
                permissions = permissions(cells[4], number),
                actions = values(cells[5], number, "Actions"),
                categories = values(cells[6], number, "Categories"),
                data = data(cells[7], number),
                why = why,
                lineNumber = number
            )
        }

        private fun buildTypes(cell: String, number: Int): Set<String>? {
            if (cell == "all") return null
            val types = cell.split(",").map { it.trim() }
            val bad = types.firstOrNull { !BUILD_TYPE.matches(it) || it == "all" }
            if (bad != null) {
                fail(number, "bad build type \"$bad\": write all, or build type names such as debug, benchmark")
            }
            if (types.toSet().size != types.size) fail(number, "the Build types cell repeats a build type")
            return types.toSet()
        }

        private fun permissions(cell: String, number: Int): String {
            if (cell == ExportedCells.NONE) return ExportedCells.NONE
            val names = ManifestRules.PERMISSION_ATTRIBUTES
            val order = names.joinToString(", ") { "$it=..." }
            var last = -1
            return cell.split(WHITESPACE).joinToString(" ") { token ->
                val name = token.substringBefore('=', missingDelimiterValue = "")
                val index = names.indexOf(name)
                if (index < 0) fail(number, "bad permission token \"$token\": write -, or $order")
                if (index <= last) fail(number, "the Permissions cell must give $order at most once each, in order")
                last = index
                val value = ExportedCells.decode(token.substringAfter('='), number, "Permissions")
                "$name=${ExportedCells.encode(value)}"
            }
        }

        private fun values(cell: String, number: Int, column: String): List<String> {
            if (cell == ExportedCells.NONE) return emptyList()
            val items = cell.split(",").map { it.trim() }
            if (items.any { it.isEmpty() }) fail(number, "the $column cell has an empty item")
            val decoded = items.map { ExportedCells.decode(it, number, column) }
            if (decoded.toSet().size != decoded.size) fail(number, "the $column cell repeats a value")
            return decoded.sorted()
        }

        private fun data(cell: String, number: Int): List<String> {
            if (cell == ExportedCells.NONE) return emptyList()
            val elements = cell.split(";").map { it.trim() }
            if (elements.any { it.isEmpty() }) fail(number, "the Data cell has an empty <data> element")
            val canonical = elements.map { element ->
                val pairs = element.split(WHITESPACE).map { token ->
                    val name = token.substringBefore('=', missingDelimiterValue = "")
                    if (!ATTRIBUTE_NAME.matches(name)) {
                        fail(number, "bad data token \"$token\": write name=value, such as scheme=https")
                    }
                    name to ExportedCells.decode(token.substringAfter('='), number, "Data")
                }
                if (pairs.map { it.first }.toSet().size != pairs.size) {
                    fail(number, "a <data> element in the Data cell names an attribute twice")
                }
                ExportedCells.dataElement(pairs)
            }
            if (canonical.toSet().size != canonical.size) fail(number, "the Data cell repeats a <data> element")
            return canonical.sorted()
        }

        private fun overlap(first: Set<String>?, second: Set<String>?): Boolean =
            first == null || second == null || first.any { it in second }

        private fun fail(line: Int, message: String): Nothing = throw IllegalArgumentException("line $line: $message")
    }
}

/**
 * How values are written in the list's cells: "-" for none; any character that would break the table, a list or
 * a web page's display (space, % | ; , ` \ < > & and anything outside printable ASCII) is written as %XX, one
 * per UTF-8 byte, with capital hex digits. So every value has exactly one written form, and rows compare as text.
 */
private object ExportedCells {
    const val NONE = "-"
    private const val ESCAPED = "%|;,`\\<>&"
    private const val HEX = "0123456789ABCDEF"

    fun encode(value: String): String {
        if (value == NONE) return "%2D"
        val out = StringBuilder()
        for (byte in value.toByteArray(Charsets.UTF_8)) {
            val code = byte.toInt() and 0xFF
            if (code <= 0x20 || code >= 0x7F || Char(code) in ESCAPED) {
                out.append('%').append(HEX[code shr 4]).append(HEX[code and 0xF])
            } else {
                out.append(Char(code))
            }
        }
        return out.toString()
    }

    /** The plain value of one written value; refuses anything [encode] would have escaped, and a bad %XX. */
    fun decode(raw: String, line: Int, column: String): String {
        val bytes = ByteArrayOutputStream()
        var index = 0
        while (index < raw.length) {
            val char = raw[index]
            if (char == '%') {
                val high = HEX.indexOf(raw.getOrElse(index + 1) { ' ' }.uppercaseChar())
                val low = HEX.indexOf(raw.getOrElse(index + 2) { ' ' }.uppercaseChar())
                if (high < 0 || low < 0) {
                    throw IllegalArgumentException("line $line: the $column cell has a % without two hex digits")
                }
                bytes.write(high * 16 + low)
                index += 3
            } else {
                if (char.code <= 0x20 || char.code >= 0x7F || char in ESCAPED) {
                    throw IllegalArgumentException(
                        "line $line: the $column cell holds '$char' in a value; write it as ${encode(char.toString())}"
                    )
                }
                bytes.write(char.code)
                index += 1
            }
        }
        return String(bytes.toByteArray(), Charsets.UTF_8)
    }

    /** One `<data>` element's cell form: its android attributes sorted by name, as `name=value` words. */
    fun dataElement(attributes: List<Pair<String, String>>): String =
        attributes.sortedBy { it.first }.joinToString(" ") { (name, value) -> "$name=${encode(value)}" }

    /** A list of plain values as a cell: "-" when empty, else sorted and joined by ", ". */
    fun values(values: List<String>): String =
        if (values.isEmpty()) NONE else values.sorted().joinToString(", ") { encode(it) }

    /** A list of `<data>` cell forms as a cell: "-" when empty, else sorted and joined by "; ". */
    fun data(elements: List<String>): String = if (elements.isEmpty()) NONE else elements.sorted().joinToString("; ")
}
