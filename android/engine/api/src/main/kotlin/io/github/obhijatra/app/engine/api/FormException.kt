// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/**
 * Every reason the engine refuses a form, a record or an answer. [key] is the same on every platform: the app
 * chooses its wording by it, and logs may hold it.
 */
enum class FormErrorCode(val key: String) {
    FORM_NOT_XML("form_not_xml"),
    FORM_TOO_LARGE("form_too_large"),
    FORM_TOO_DEEP("form_too_deep"),
    FORM_HAS_DOCTYPE("form_has_doctype"),

    /** `what` is missing. */
    FORM_INCOMPLETE("form_incomplete"),

    /** A rule cannot be read: `expression`. */
    FORM_EXPRESSION("form_expression"),

    /** `functions` that this app does not have. */
    FORM_FUNCTION_MISSING("form_function_missing"),

    /** Rules that depend on themselves: `fields`. */
    FORM_CYCLE("form_cycle"),

    /** The file `name` did not come with the form. */
    FORM_FILE_MISSING("form_file_missing"),

    /** The file `name` cannot be read: `reason`. */
    FORM_FILE_UNREADABLE("form_file_unreadable"),

    /** The question `field` stands in two places. */
    FORM_DUPLICATE_QUESTION("form_duplicate_question"),

    /** The rule for `field` has a `pattern` (`regex`) that is none, or not one that this app knows: `reason`. */
    FORM_PATTERN("form_pattern"),

    /** The rule for `field` has a `pattern` that could keep the phone busy without end: `reason`. */
    FORM_PATTERN_UNSAFE("form_pattern_unsafe"),

    /** Anything else: `reason`. */
    FORM_UNUSABLE("form_unusable"),
    RECORD_NOT_XML("record_not_xml"),

    /** The record is of the form `found`, not of `expected`. */
    RECORD_WRONG_FORM("record_wrong_form"),

    /** The question `field` does not take this: `reason`. */
    ANSWER_INVALID("answer_invalid"),
    QUESTION_READONLY("question_readonly"),

    /** The form fixes the number of entries of the repeat `field`. */
    REPEAT_FIXED("repeat_fixed"),

    /** The repeat `field` has as many entries as one record may hold: `most`. */
    REPEAT_FULL("repeat_full"),
    FIELD_UNKNOWN("field_unknown"),

    /** A rule of the form took longer than the app allows. */
    RULE_TOO_SLOW("rule_too_slow"),
    SESSION_CLOSED("session_closed")
}

/**
 * Something the engine cannot do. [details] fill in the wording of [code]; they name fields, files and functions
 * of the form, never answers. The message is for developers and tests, not for people who fill in forms.
 */
class FormException(val code: FormErrorCode, val details: Map<String, String> = emptyMap(), cause: Throwable? = null) :
    Exception(messageOf(code, details), cause) {
    private companion object {
        fun messageOf(code: FormErrorCode, details: Map<String, String>): String =
            if (details.isEmpty()) code.key else code.key + details.entries.joinToString("; ", ": ") { it.value }
    }
}
