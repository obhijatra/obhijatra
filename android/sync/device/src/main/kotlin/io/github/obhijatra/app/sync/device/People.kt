// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import io.github.obhijatra.app.core.crypto.StretchCost
import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers

/** What the app tells the [Device] about itself. */
class DeviceOptions(
    /** Version of the app. */
    val version: String,
    val about: AboutDevice,
    /** The language the app is shown in now. */
    val language: () -> String,
    /** Where everything that takes a while is done. It must be able to wait for disks and networks. */
    val work: CoroutineDispatcher = Dispatchers.IO,
    /** Only for tests: a PIN check that is not slow. Left out, it is chosen to suit this phone. */
    val pinCost: StretchCost? = null
)

/** Someone who uses this phone, as the lock screen shows them. */
data class Person(
    val id: String,
    /** "" while the phone does not give out the key for names, and for a store that was wiped. */
    val name: String,
    val siteName: String,
    /** The names are damaged and stay "", so there is no use in waiting for them. The PIN may still open the store. */
    val nameDamaged: Boolean,
    /** After ten wrong PINs only a new code gives access again. */
    val pinLocked: Boolean,
    /** Milliseconds until a PIN may be tried again. When they are over, the list of people changes by itself. */
    val waitMs: Long,
    /**
     * How many more wrong PINs the store stands before it is locked for good; null when the last one was right, or
     * none is left. Somebody else may have used up the others, so the person has to hear of the last ones first.
     */
    val triesLeft: Int?,
    /**
     * Nobody can open this store any more: its data was wiped, or its PIN is lost and the person has joined again.
     * It is kept only until its sealed records are sent, so screens need not offer it.
     */
    val leftover: Boolean,
    /**
     * Not "" when the server does not accept this device any more, and why. Finished records are still sent, and a
     * person at the office decides about them. A new code connects the person again.
     */
    val refused: String,
    /**
     * The person has a newer store on this phone, with this ID: they had to connect again. "" if not. Lists of
     * names need only the newest; [Device.earlier] finds what is left in this one.
     */
    val newer: String
)

/** The store of an earlier enrolment, from which something can still be brought over, or in which drafts are lost. */
data class Earlier(
    val id: String,
    /** "" when it was wiped. */
    val name: String,
    val siteName: String,
    /**
     * False when the server does not know the old device, for example because it was set up again from a backup, and
     * gave the person a new account. Only they can say whether this is theirs.
     */
    val sameAccount: Boolean,
    /**
     * With the old PIN. If not, there were too many wrong ones, or the store was wiped: its [drafts] are lost for
     * good, and only what is [waiting] is still sent.
     */
    val canOpen: Boolean,
    /** As in [Person]. */
    val triesLeft: Int?,
    /** Finished records that wait there, and when the first and the last were finished; 0 if none. */
    val waiting: Int,
    val finishedFrom: Long,
    val finishedTo: Long,
    val drafts: Int,
    /**
     * The person has said yes before, and what needs the old PIN is still there, or was lost with it. Screens need not
     * ask again by themselves.
     */
    val agreed: Boolean
)

/** A server that says who it is. The code has not been sent to it. */
data class FoundSite(
    val name: String,
    val url: String,
    /** The start of its fingerprint, to compare with the administrator's screen. */
    val fingerprint: String,
    /** For [Device.enrol], once the person has said that the fingerprints are the same. */
    val link: EnrolmentLink,
    /** Not null if the person has to answer one more question before the code may go. */
    val newKey: NewKey? = null
)

/**
 * A server says that it is a site at which somebody on this phone has enrolled already, but has neither the key that
 * counts there nor one that was announced. Either the office has changed its key, or somebody else has made the code:
 * the ID of a site is no secret. Only the office can say which. Whoever goes on gives this key the place of the old
 * one, also for the records that wait on this phone (contracts/osp-v1.md, section 3, step 1).
 */
data class NewKey(
    /** The ID of the site. */
    val site: String,
    /** The whole fingerprint of the new key. */
    val fingerprint: String,
    /** The name under which this phone knows the site, or its address while the name cannot be read. */
    val knownAs: String
)

/** The server that a person has joined, for the page that tells about the app. */
data class ServerFacts(
    /** For example https://survey.example.org. */
    val address: String,
    /** Of the key it signs with, in full. */
    val fingerprint: String,
    /** The ID by which it knows this phone. */
    val device: String
)

/** The answer to a code that was accepted. The next step is choosing a PIN: [Device.createVault]. */
data class Enrolment(val id: String, val person: String, val siteName: String)

/** How work in the background ended. What comes later here outweighs what comes before it. */
enum class BackgroundResult {
    /** Nothing is waiting on this phone that could go by itself. */
    DONE,

    /** All that is waiting are large files that are not to go over a metered network such as mobile data. */
    NEEDS_WIFI,

    /** Something is waiting for a better connection, or for the time of its next try. */
    LATER
}
