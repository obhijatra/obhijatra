// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.StringReader
import javax.xml.XMLConstants
import javax.xml.parsers.DocumentBuilderFactory
import org.w3c.dom.Element
import org.w3c.dom.NodeList
import org.xml.sax.InputSource
import org.xml.sax.SAXException
import org.xml.sax.SAXParseException
import org.xml.sax.helpers.DefaultHandler

/**
 * What has to be true of the merged AndroidManifest.xml of every build variant of the app, whatever our modules or a
 * new version of a library bring in:
 *
 * - the parts of the app that other apps can open are exactly those in docs/security/exported-components.md, and none is
 *   opened further by a <path-permission>;
 * - the permissions, the parts of a phone without which the app is of no use, and the questions about other apps are
 *   exactly those in docs/security/permissions.md;
 * - every activity has android:taskAffinity="", so that no other app can put its screens among ours;
 * - nothing goes into a backup of Android, and the app's own rules for encryption on the way are in force ([settings]);
 * - only the debug build can be looked into while it runs, and only under the ID of a test app; none is open to tools
 *   that measure (profileable);
 * - no large heap, and no element in a strange XML namespace: Android might read it all the same, by its local name.
 */
object ManifestRules {
    const val CODE = "OBHIJATRA_MANIFEST_RULES"
    const val ANDROID_NS = "http://schemas.android.com/apk/res/android"

    /**
     * Exactly these values, in every build. What stands in the two files is looked at by the app's ManifestTest, for the
     * test build and for the release. Without a word about usesCleartextTraffic the second file alone decides.
     */
    val settings: Map<String, String?> = mapOf(
        "allowBackup" to "false",
        "fullBackupContent" to "false",
        "dataExtractionRules" to "@xml/data_extraction_rules",
        "networkSecurityConfig" to "@xml/network_security_config",
        "usesCleartextTraffic" to null
    )

    private const val DEBUGGABLE_BUILD_TYPE = "debug"
    private val testIds = listOf(".debug", ".testlab")

    /** This option of aapt2, the tool that packs the manifest, makes an app debuggable behind the manifest's back. */
    private const val DEBUG_MODE = "--debug-mode"

    private val components = listOf("activity", "activity-alias", "service", "receiver", "provider")
    private val guards = listOf("permission", "readPermission", "writePermission")

    /** Android knows "sdk-m" as another name of "sdk-23". */
    private val permissions = listOf(
        "uses-permission",
        "uses-permission-sdk-23",
        "uses-permission-sdk-m",
        "permission",
        "permission-group",
        "permission-tree"
    )

    /** One build variant of an app, as the Android Gradle Plugin knows it. */
    data class Variant(
        /** The folder from the top of the repository, such as "android/app". */
        val module: String,
        val buildType: String,
        val namespace: String,
        val applicationId: String,
        val debuggable: Boolean,
        /** What the build passes on to aapt2. */
        val aaptParameters: List<String> = emptyList()
    )

    /** What is wrong, and what the manifest has to do with each of the lists: the compared cells of its rows. */
    data class Result(val problems: List<String>, val found: Map<ReviewedList, List<String>> = emptyMap())

    fun check(manifest: String, lists: Map<ReviewedList, List<ReviewedList.Row>>, variant: Variant): Result {
        val root = try {
            read(manifest)
        } catch (error: SAXException) {
            return Result(listOf("the merged manifest cannot be read: ${error.message}"))
        }
        if (root.nodeName != "manifest") {
            return Result(listOf("the merged manifest cannot be read: it begins with <${root.nodeName}>"))
        }
        val found = mapOf(
            ReviewedList.EXPORTED to exported(root, variant),
            ReviewedList.REQUESTS to requests(root, variant)
        )
        val problems = strangeElements(root) + oddExported(root, variant) +
            found.flatMap { (list, keys) ->
                list.compare(keys, lists.getValue(list), variant.module, variant.buildType)
            } +
            affinities(root, variant) + application(root) + debuggable(root, variant) +
            root.all("profileable").map { "a <profileable> element; no build is open to tools that measure" } +
            root.all("path-permission").map { "a <path-permission> element; it lets others past a part's permission" }
        return Result(problems.distinct(), found)
    }

    private fun strangeElements(root: Element): List<String> = root.all("*").filter { it.namespaceURI != null }
        .map { "the element <${it.nodeName}> is in a namespace that these rules do not read" }

    private fun oddExported(root: Element, variant: Variant): List<String> = components.flatMap { root.all(it) }
        .filter { it.android("exported") !in listOf(null, "true", "false") }
        .map { "${it.localName} ${it.className(variant)} has android:exported=\"${it.android("exported")}\"" }

    /** One entry for each intent filter of a component that other apps can open, or one if it has none. */
    private fun exported(root: Element, variant: Variant): List<String> = components.flatMap { root.all(it) }
        .filter { part ->
            val said = part.android("exported")
            if (said != null) said == "true" else part.localName != "provider" && part.all("intent-filter").isNotEmpty()
        }
        .flatMap { part ->
            val permission = ListCell.attributes(guards.mapNotNull { name -> part.android(name)?.let { name to it } })
            // Who opens an alias opens the activity behind it.
            val isAlias = part.localName == "activity-alias"
            val target = if (isAlias) " of " + ListCell.value(part.className(variant, "targetActivity")) else ""
            val component = listOf(part.localName + target, ListCell.value(part.className(variant)), permission)
            val filters = part.all("intent-filter").map { filter ->
                listOf(
                    ListCell.values(filter.all("action").map { it.android("name").orEmpty() }),
                    ListCell.values(filter.all("category").map { it.android("name").orEmpty() }),
                    filter.all("data").map { ListCell.attributes(it.androidAttributes()) }.distinct().sorted()
                        .joinToString("; ").ifEmpty { "-" }
                )
            }
            filters.ifEmpty { listOf(listOf("-", "-", "-")) }.map { (component + it).joinToString(" | ") }
        }
        .distinct()

    /**
     * Permissions, features without which nobody may install the app, and questions about other apps. A name that begins
     * with the app's own ID, which differs between builds, is written with "${applicationId}" there.
     */
    private fun requests(root: Element, variant: Variant): List<String> {
        val features = root.all("uses-feature").filter { it.android("required") != "false" }
        val questions = root.all("queries").flatMap { it.children() }
        return (permissions.flatMap { root.all(it) } + features + questions).map { element ->
            val own = element.androidAttributes()
            val inside = element.all("*").flatMap { child ->
                child.androidAttributes().map { (name, value) -> "${child.localName}.$name" to value }
            }
            val kind = (if (element.parentNode.localName == "queries") "queries " else "") + element.localName
            val name = own.firstOrNull { it.first == "name" }?.let { ListCell.value(it.second) } ?: "-"
            val isOwn = name.startsWith("${variant.applicationId}.")
            val general = if (isOwn) "\${applicationId}" + name.removePrefix(variant.applicationId) else name
            val limits = ListCell.attributes(own.filter { it.first != "name" } + inside)
            listOf(kind, general, limits).joinToString(" | ")
        }.distinct()
    }

    private fun affinities(root: Element, variant: Variant): List<String> = root.all("activity")
        .filter { it.android("taskAffinity") != "" }
        .map { "activity ${it.className(variant)} does not set android:taskAffinity=\"\"" }

    private fun application(root: Element): List<String> {
        val application = root.all("application").singleOrNull() ?: return listOf("there is not one <application>")
        val wrong = settings.filter { (name, value) -> application.android(name) != value }.map { (name, value) ->
            val now = application.android(name)?.let { "is \"$it\"" } ?: "is missing"
            "android:$name $now; it has to be ${value?.let { "\"$it\"" } ?: "left out"}"
        }
        return if (application.android("largeHeap") == null) wrong else wrong + "android:largeHeap is set"
    }

    /** aapt2 takes " TRUE " and references for true as well, so only an exact "false" counts as not debuggable. */
    private fun debuggable(root: Element, variant: Variant): List<String> {
        val inManifest = root.all("application").any { it.android("debuggable") !in listOf(null, "false") }
        val ways = listOf(
            "the build type" to variant.debuggable,
            "the merged manifest" to inManifest,
            "aapt2 $DEBUG_MODE" to (DEBUG_MODE in variant.aaptParameters)
        ).filter { it.second }.joinToString { it.first }
        return when {
            ways.isEmpty() -> emptyList()

            variant.buildType != DEBUGGABLE_BUILD_TYPE ->
                listOf("debuggable by $ways; only the $DEBUGGABLE_BUILD_TYPE build may be")

            testIds.none(variant.applicationId::endsWith) ->
                listOf(
                    "debuggable, but ${variant.applicationId} is not the ID of a test app (${testIds.joinToString()})"
                )

            else -> emptyList()
        }
    }

    /** Without document types, and so without anything from outside the text. */
    private fun read(manifest: String): Element {
        val factory = DocumentBuilderFactory.newDefaultInstance()
        factory.isNamespaceAware = true
        factory.setFeature("http://apache.org/xml/features/disallow-doctype-decl", true)
        factory.setFeature(XMLConstants.FEATURE_SECURE_PROCESSING, true)
        // The default handler would print to the console and go on after some mistakes.
        val strict = object : DefaultHandler() {
            override fun error(mistake: SAXParseException) = throw mistake

            override fun fatalError(mistake: SAXParseException) = throw mistake
        }
        return factory.newDocumentBuilder().apply { setErrorHandler(strict) }
            .parse(InputSource(StringReader(manifest))).documentElement
    }

    /** ".Name" and a name without a dot belong to the namespace. */
    private fun Element.className(variant: Variant, attribute: String = "name"): String {
        val name = android(attribute).orEmpty()
        return when {
            name.startsWith(".") -> variant.namespace + name
            '.' in name -> name
            else -> "${variant.namespace}.$name"
        }
    }

    private fun Element.android(name: String): String? =
        if (hasAttributeNS(ANDROID_NS, name)) getAttributeNS(ANDROID_NS, name) else null

    private fun Element.androidAttributes(): List<Pair<String, String>> =
        (0 until attributes.length).map(attributes::item).filter { it.namespaceURI == ANDROID_NS }
            .map { it.localName to it.nodeValue }

    /** Every element below this one with this local name ("*": any), in whatever namespace. */
    private fun Element.all(localName: String): List<Element> = getElementsByTagNameNS("*", localName).elements()

    private fun Element.children(): List<Element> = childNodes.elements()

    private fun NodeList.elements(): List<Element> = (0 until length).mapNotNull { item(it) as? Element }
}
