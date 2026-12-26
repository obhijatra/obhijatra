// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

/** An invented form with every kind of question, one after another. */
internal object Household {
    private const val REQUIRED = "required=\"true()\""

    fun form(): TestForm = TestForm("Household survey").named("concat(/data/head, ' · ', /data/house)")
        .ask(
            "welcome",
            "Read this out: thank you for your time.",
            "এটি পড়ে শোনান: সময় দেওয়ার জন্য ধন্যবাদ।",
            rules = "readonly=\"true()\""
        )
        .ask(
            "head",
            "What is the name of the head of the household?",
            "খানার প্রধানের নাম কী?",
            rules = REQUIRED,
            hint = "First and last name" to "পুরো নাম",
            guidance = "Ask an adult who lives here." to "এখানে থাকেন এমন একজন প্রাপ্তবয়স্ককে জিজ্ঞাসা করুন।"
        )
        .ask("house", "House number", "বাড়ির নম্বর", appearance = "numbers")
        .ask("story", "What has changed since last year?", "গত বছর থেকে কী বদলেছে?", appearance = "multiline")
        .ask(
            "people",
            "How many people usually live here?",
            "এই খানায় সাধারণত কতজন মানুষ থাকেন?",
            "int",
            rules = "$REQUIRED constraint=\". &gt; 0 and . &lt; 31\" jr:constraintMsg=\"Enter a number from 1 to 30.\""
        )
        .ask("rice", "How much rice was bought?", "কত চাল কেনা হয়েছে?", "decimal", appearance = "thousands-sep")
        .ask("visit", "When was the last visit?", "শেষ পরিদর্শন কবে হয়েছিল?", "date")
        .ask("moved", "When did you move here?", "কবে এখানে এসেছেন?", "date", appearance = "month-year")
        .ask("built", "In which year was the house built?", "বাড়িটি কোন বছরে তৈরি?", "date", appearance = "year")
        .ask("start", "When does the market open?", "বাজার কখন খোলে?", "time")
        .ask("meeting", "When is the next meeting?", "পরের সভা কখন?", "dateTime")
        .choose(
            "water",
            "What is the main source of drinking water?",
            "খাবার পানির প্রধান উৎস কী?",
            *WATER,
            rules = REQUIRED
        )
        .choose("goods", "Which of these does the household own?", "এই খানার কী কী আছে?", *GOODS, tag = "select")
        .choose("village", "Which village is this?", "এটি কোন গ্রাম?", *villages(60))
        .choose("month", "In which month?", "কোন মাসে?", *WATER, appearance = "minimal")
        .choose("needs", "Put these needs in order", "প্রয়োজনগুলো সাজান", *GOODS, tag = "odk:rank")
        .ask(
            "health",
            "How is your health today?",
            "আজ আপনার স্বাস্থ্য কেমন?",
            "int",
            "range",
            attributes = "start=\"0\" end=\"10\" step=\"1\""
        )
        .ask("consent", "I have explained the survey", "আমি জরিপটি বুঝিয়ে বলেছি", tag = "trigger", rules = REQUIRED)
        .ask(
            "photo",
            "Take a photo of the well",
            "নলকূপের একটি ছবি তুলুন",
            "binary",
            "upload",
            attributes = "mediatype=\"image/*\"",
            media = mapOf("image" to "well.png")
        )
        .ask("card", "Scan the card", "কার্ডটি স্ক্যান করুন", "barcode")
        .ask("place", "Record the location of this household", "এই খানার অবস্থান নিন", "geopoint")
        .ask("paper", "Add the document", "কাগজটি যোগ করুন", "binary", "upload", attributes = "mediatype=\"*/*\"")
        .ask(
            "sign",
            "Please sign here",
            "এখানে সই করুন",
            "binary",
            "upload",
            "signature",
            attributes = "mediatype=\"image/*\""
        )
        .ask(
            "voice",
            "Record a greeting",
            "একটি শুভেচ্ছা রেকর্ড করুন",
            "binary",
            "upload",
            attributes = "mediatype=\"audio/*\""
        )
        .repeat("member", "Household member", "খানার সদস্য") {
            ask("name", "Name", "নাম", rules = REQUIRED)
            ask("age", "Age in years", "বয়স (বছর)", "int", rules = "$REQUIRED constraint=\". &lt; 120\"")
        }
        .group("animals", "Animals", "পশুপাখি", "field-list") {
            ask("cows", "Cows", "গরু", "int", rules = REQUIRED)
            ask("goats", "Goats", "ছাগল", "int", rules = REQUIRED)
            choose(
                "sold",
                "Were any sold this year?",
                "এ বছর কি বিক্রি হয়েছে?",
                Triple("yes", "Yes", "হ্যাঁ"),
                Triple("no", "No", "না")
            )
        }

    private val WATER = arrayOf(
        Triple("tube", "Tube well", "নলকূপ"),
        Triple("deep", "Deep tube well", "গভীর নলকূপ"),
        Triple("tap", "Piped water (tap)", "পাইপের পানি (ট্যাপ)"),
        Triple("pond", "Pond or river", "পুকুর বা নদী"),
        Triple("rain", "Rainwater", "বৃষ্টির পানি")
    )
    private val GOODS = arrayOf(
        Triple("phone", "Mobile phone", "মোবাইল ফোন"),
        Triple("cycle", "Bicycle", "সাইকেল"),
        Triple("sewing", "Sewing machine", "সেলাই মেশিন")
    )

    private fun villages(count: Int) = Array(count) { Triple("v$it", "Village ${it + 1}", "গ্রাম ${it + 1}") }
}
