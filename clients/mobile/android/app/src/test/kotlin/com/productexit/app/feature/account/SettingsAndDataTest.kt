package com.productexit.app.feature.account

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.feature.common.Loadable
import com.productexit.app.model.KycStatus
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val SETTINGS = "/api/v1/me/settings"

private fun settings(offers: Boolean = true, bids: Boolean = true, currency: String = "EUR", zone: String = "America/Denver") =
    """{"notifyOffers":$offers,"notifyBids":$bids,"notifyDeals":true,"notifyMessages":true,"notifyMarketing":false,
        "notifyWatchlist":true,"notifyReports":true,"notifyDigest":true,"displayCurrency":"$currency","timezone":"$zone"}"""

class NotificationSettingsTest {
    /** What the server has. A PUT replaces it. */
    @Volatile private var stored = settings()
    @Volatile private var onPut: (() -> MockResponse)? = null

    private suspend fun model(t: TestApi): NotificationSettings {
        t.signIn()
        t.on(SETTINGS) {
            if (it.method == "PUT") onPut?.let { refuse -> return@on refuse() }
            if (it.method == "PUT") stored = it.body
            TestApi.json(stored)
        }
        return NotificationSettings(t.session, t.api) { listOf("USD", "EUR") }.also { it.sessionChanged() }
    }

    private val NotificationSettings.now get() = state.value
    private fun TestApi.saves() = sent("PUT", SETTINGS).map { it.jsonObject }

    @Test
    fun `reads them`() = accountTest { t ->
        val model = model(t)
        assertEquals("7 of 8 on", model.now.summary)
        assertEquals("EUR", model.now.displayCurrency)
        assertEquals(listOf("USD", "EUR"), model.now.currencies)
    }

    @Test
    fun `saving sends all ten fields`() = accountTest { t ->
        val model = model(t)
        model.set(EmailKind.Offers, false)
        assertEquals(json(settings(offers = false)), t.saves().single())
        assertTrue(model.now.saved)
        model.set(EmailKind.Offers, false)
        assertEquals(1, t.saves().size)
        val documented = contractSchema("AccountSettings").map { it.trim().substringBefore(':') }
        for (key in t.saves().single().keys) assertTrue(key, key in documented)
    }

    @Test
    fun `a change that is refused goes back and says why`() = accountTest { t ->
        val model = model(t)
        onPut = { TestApi.error(400, "VALIDATION_FAILED", "Choose a valid time zone.") }
        model.setTimeZone("Mars/Base")
        assertEquals("America/Denver", model.now.value?.timezone)
        assertEquals("That change wasn't saved. Choose a valid time zone.", model.now.notice)
        model.clearMessages()
        assertNull(model.now.notice)
    }

    @Test
    fun `a lost answer that saved it counts as saved`() = accountTest { t ->
        val model = model(t)
        onPut = { lost.also { stored = settings(offers = false) } }
        model.set(EmailKind.Offers, false)
        assertTrue(model.now.saved)
        assertEquals(1, t.saves().size)
        assertEquals(false, model.now.value?.notifyOffers)
    }

    /** Such as from the unsubscribe link in an email. */
    @Test
    fun `what was turned off elsewhere stays off`() = accountTest { t ->
        val model = model(t)
        stored = settings(bids = false)
        model.set(EmailKind.Offers, false)
        assertEquals(json(settings(offers = false, bids = false)), t.saves().single())
        assertEquals(false, model.now.value?.notifyBids)
    }

    /** Holds the answer to the next GET, made at once from what is stored now. */
    private fun holdNextRead(t: TestApi, gate: Gate) {
        val reads = AtomicInteger()
        t.on(SETTINGS) {
            if (it.method == "PUT") stored = it.body
            val answer = TestApi.json(stored)
            if (it.method == "GET" && reads.getAndIncrement() == 0) gate.hold()
            answer
        }
    }

    @Test
    fun `a load that began before a save is dropped`() = accountTest { t ->
        val model = model(t)
        val gate = Gate()
        holdNextRead(t, gate)
        val loading = launch { model.load() }
        gate.awaitReached()
        model.set(EmailKind.Offers, false)
        gate.open()
        loading.join()
        assertEquals(false, model.now.value?.notifyOffers)
        assertTrue(model.now.saved)
    }

    @Test
    fun `an older answer never replaces a newer one`() = accountTest { t ->
        val model = model(t)
        val gate = Gate()
        holdNextRead(t, gate)
        val older = launch { model.load() }
        gate.awaitReached()
        stored = settings(offers = false)
        model.load()
        gate.open()
        older.join()
        assertEquals(false, model.now.value?.notifyOffers)
    }

    @Test
    fun `two quick changes both stick, and one can be changed back`() = accountTest { t ->
        val model = model(t)
        val gate = Gate()
        holdNextRead(t, gate)
        val first = launch { model.set(EmailKind.Offers, false) }
        gate.awaitReached()
        model.set(EmailKind.Digest, false)
        model.set(EmailKind.Offers, true)
        assertTrue(model.now.saving)
        gate.open()
        first.join()
        assertEquals(JsonPrimitive(true), t.saves().last()["notifyOffers"])
        assertEquals(JsonPrimitive(false), t.saves().last()["notifyDigest"])
        assertEquals(true to false, model.now.value?.let { it.notifyOffers to it.notifyDigest })
        assertTrue(model.now.saved)
        assertFalse(model.now.saving)
    }

    @Test
    fun `a failed reload keeps them and says so`() = accountTest { t ->
        val model = model(t)
        t.on(SETTINGS) { TestApi.error(500, "INTERNAL", "Oops") }
        model.load()
        assertEquals("Oops", (model.now.settings as Loadable.Loaded).refreshError)
    }

    @Test
    fun `a failed first load can be tried again`() = accountTest { t ->
        t.signIn()
        t.on(SETTINGS) { TestApi.error(500, "INTERNAL", "Oops") }
        val model = NotificationSettings(t.session, t.api) { emptyList() }
        model.sessionChanged()
        assertEquals("Oops", (model.now.settings as Loadable.Failed).message)
        t.on(SETTINGS) { TestApi.json(settings(currency = "")) }
        model.load()
        assertNotNull(model.now.value)
        assertNull(model.now.displayCurrency)
    }

    /** The last person's change is still on its way when the next one signs in. */
    @Test
    fun `the next person gets their own`() = accountTest { t ->
        val model = model(t)
        val gate = Gate()
        t.on(SETTINGS) {
            if (it.auth!!.contains("ann")) gate.hold()
            TestApi.json(settings(currency = "USD"))
        }
        val saving = launch { model.set(EmailKind.Offers, false) }
        gate.awaitReached()
        t.session.signOut()
        model.sessionChanged()
        assertNull(model.now.value)
        assertNull(model.now.displayCurrency)
        t.signIn("bob")
        model.sessionChanged()
        gate.open()
        saving.join()
        assertEquals("USD", model.now.displayCurrency)
        assertEquals(true, model.now.value?.notifyOffers)
        assertFalse(model.now.saving || model.now.saved)
        assertEquals(0, t.saves().size)
    }

    @Test
    fun `time zones are found by city`() {
        fun ids(text: String) = TimeZoneChoice.matching(text).map { it.id }
        assertEquals(listOf("America/Denver"), ids("denver"))
        assertEquals("America, New York", TimeZoneChoice.matching("new york").first().name)
        assertEquals("UTC", ids("").first())
        assertTrue(ids("atlantis").isEmpty())
        assertEquals(listOf("America/Sao_Paulo"), ids("São Paulo"))
    }
}

class IdentityTest {
    private val path = "/api/v1/me/identity-verification"

    private fun status(status: String) = me(more = """"kycStatus":"$status"""")

    private suspend fun check(t: TestApi, saved: SavedStateHandle = SavedStateHandle()): IdentityViewModel {
        t.on("$path/refresh") { TestApi.json("{}") }
        return IdentityViewModel(t.signInWith(status("unverified")), saved)
    }

    private suspend fun IdentityViewModel.open() {
        start()
        until { !busy }
    }

    @Test
    fun `opens Stripe, then reads how it went`() = accountTest { t ->
        val check = check(t)
        t.on(path) { TestApi.json("""{"user":{},"verificationUrl":"https://verify.stripe.com/start/x"}""") }
        check.open()
        assertEquals("https://verify.stripe.com/start/x", check.page)
        check.opened()
        assertNull(check.page)
        t.on(ME) { status("pending") }
        check.resumed()
        until { !check.busy }
        assertEquals(KycStatus.Pending, check.status)
        assertFalse(check.status.canStart)
        var waits = 0
        check.watch { if (++waits == 2) t.on(ME) { status("verified") } }
        assertEquals(2, waits)
        assertEquals(KycStatus.Verified, check.status)
        val calls = t.calls("$path/refresh").size
        check.resumed() // not from Stripe this time
        assertEquals(calls, t.calls("$path/refresh").size)
    }

    @Test
    fun `opens nothing else`() = accountTest { t ->
        val check = check(t)
        for (address in listOf("https://evil.test/stripe.com", "http://verify.stripe.com/x", "https://stripe.com.evil.test/", "")) {
            t.on(path) { TestApi.json("""{"user":{},"verificationUrl":"$address"}""") }
            check.open()
            assertNull(address, check.page)
            assertEquals(address, address.isEmpty(), check.notice == null)
        }
    }

    @Test
    fun `without Stripe it says so plainly`() = accountTest { t ->
        val check = check(t)
        t.on(path) { TestApi.error(503, "UNAVAILABLE", "Add a Stripe secret key to enable it.") }
        check.open()
        assertTrue(check.notice!!.contains("isn't available"))
        assertFalse(check.notice!!.contains("key"))
    }

    /** The system may close the app while they are at Stripe. */
    @Test
    fun `coming back after the process ended still reads it`() = accountTest { t ->
        val saved = SavedStateHandle()
        check(t, saved).opened()
        val check = check(t, saved)
        t.on("$path/refresh") { TestApi.error(500, "INTERNAL", "Oops") }
        check.resumed()
        until { !check.busy }
        assertEquals("Couldn't check how it went. Oops", check.notice)
    }
}

class DataExportTest {
    private val path = "/api/v1/me/export"
    private val zip = "PK\u0003\u0004zip"

    private class Memory : ExportMemory {
        var saved: Pair<String, String>? = null
        override fun get(userId: String) = saved?.takeIf { it.first == userId }?.second
        override fun set(userId: String, id: String?) {
            saved = id?.let { userId to it }
        }
    }

    private val memory = Memory()

    private suspend fun export(
        t: TestApi,
        account: AccountApi? = null,
        store: suspend (ByteArray) -> File = { bytes -> kotlin.io.path.createTempDirectory().toFile().resolve("x.zip").apply { writeBytes(bytes) } },
    ): DataExportViewModel {
        val who = account ?: t.signInWith(me())
        t.on(path) { TestApi.json("""{"id":"e1","status":"queued"}""", 202) }
        t.on("$path/e1") { TestApi.json("""{"id":"e1","status":"queued"}""", 202) }
        return DataExportViewModel(who, memory, store)
    }

    private suspend fun DataExportViewModel.ask() {
        password = "my password"
        request()
        until { !busy }
    }

    private fun TestApi.finish() = on("$path/e1") { MockResponse.Builder().setHeader("Content-Type", "application/zip").body(zip).build() }

    @Test
    fun `waits for it, then holds a file only until it is saved`() = accountTest { t ->
        val export = export(t)
        export.request()
        assertEquals("Enter your password.", export.notice)
        export.ask()
        assertEquals(listOf(json("""{"password":"my password"}""")), t.sent("POST", path))
        assertEquals("", export.password)
        assertEquals(ExportStep.Building, export.step)
        var waits = 0
        export.watch { if (++waits == 2) t.finish() }
        val file = (export.step as ExportStep.Ready).file
        assertEquals(zip, file.readText())

        export.saveTo { null } // their folder is gone
        until { !export.busy }
        assertNotNull(export.notice)
        assertTrue(file.exists())

        val out = ByteArrayOutputStream()
        export.saveTo { out }
        until { !export.busy }
        assertEquals(zip, out.toString())
        assertEquals(ExportStep.Stored, export.step)
        assertFalse(file.exists() || file.parentFile.exists())
        export.fetchAgain()
        assertEquals(ExportStep.Building, export.step)
    }

    @Test
    fun `leaving while it is built and coming back`() = accountTest { t ->
        val first = export(t)
        first.ask()
        val account = AccountApi(t.session, t.api, "ann")
        val later = export(t, account)
        assertEquals(ExportStep.Building, later.step)
        t.on("$path/e1") { TestApi.error(404, "NOT_FOUND", "This export has expired.") }
        later.watch { }
        assertEquals(ExportStep.None, later.step)
        assertEquals("This export has expired.", later.notice)
        assertEquals(ExportStep.None, export(t, account).step)
        memory.set("ann", "e1")
        assertEquals(ExportStep.None, export(t, AccountApi(t.session, t.api, "bob")).step)
    }

    @Test
    fun `one a day`() = accountTest { t ->
        val export = export(t)
        t.on(path) { TestApi.error(429, "RATE_LIMITED").newBuilder().setHeader("Retry-After", "86401").build() }
        export.ask()
        assertEquals(ExportStep.None, export.step)
        assertTrue(export.notice!!.contains("25 hours"))
    }

    @Test
    fun `a failure on the way keeps trying`() = accountTest { t ->
        val export = export(t)
        export.ask()
        t.on("$path/e1") { lost }
        var notice: String? = null
        export.watch {
            notice = export.notice
            t.finish()
        }
        assertTrue(notice!!.startsWith("Still trying."))
        assertNull(export.notice)
        assertTrue(export.step is ExportStep.Ready)
    }

    @Test
    fun `a file that can't be kept stops and says so`() = accountTest { t ->
        val export = export(t, store = { throw IOException() })
        export.ask()
        t.finish()
        export.watch { throw AssertionError("it asked again") }
        assertEquals(ExportStep.Unstored, export.step)
        assertNotNull(export.notice)
    }
}
