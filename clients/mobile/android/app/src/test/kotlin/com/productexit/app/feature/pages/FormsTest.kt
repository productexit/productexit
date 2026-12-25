package com.productexit.app.feature.pages

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.blocks.onMain
import com.productexit.app.feature.blocks.switchTo
import kotlinx.coroutines.async
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val NEWS = "/api/v1/newsletter"
private const val ESTIMATE = "/api/v1/valuation"
private const val REPORT = "/api/v1/valuation/report"

/** The valuation calculator and the newsletter: forms that work signed out. */
class FormsTest {
    private val accepted = TestApi.json("""{"status":"accepted"}""", 202)
    private val result = TestApi.json(
        """{"result":{"version":"v1","lowCents":25200000,"midCents":33600000,"highCents":42000050,"multipleRevenue":2.8,"multipleProfit":11.2,
            "baseMultiple":2.8,"factors":[{"label":"Low churn","delta":0.4},{"label":"Some customer concentration","delta":-0.25}]}}""",
    )

    private suspend fun TestApi.newsletter(saved: SavedStateHandle = SavedStateHandle(), key: String? = null) =
        NewsletterViewModel(api, session, saved) { key }.also { it.botCheck.load() }

    private suspend fun TestApi.valuation(saved: SavedStateHandle = SavedStateHandle(), key: String? = null) =
        ValuationViewModel(api, session, saved) { key }.also {
            it.estimateCheck.load()
            it.reportCheck.load()
        }

    private fun ValuationViewModel.type(draft: ValuationDraft) = draft.typed.forEach { (field, text) -> edit(field, text) }

    // Newsletter

    @Test
    fun `the newsletter sends only the documented fields, once`() = onMain(user = null) { t ->
        val gate = Gate()
        t.on(NEWS) { gate.hold(); accepted }
        val vm = t.newsletter()
        vm.edit(" a@x.test ")
        val first = async { vm.subscribeNow() }
        gate.awaitReached()
        vm.subscribeNow()
        gate.open()
        first.await()
        assertEquals("""{"email":"a@x.test","source":"android_app"}""", t.calls(NEWS).single().body)
        assertNull(t.calls(NEWS).single().auth)
        assertTrue(vm.state.value.sent)
        assertEquals("", vm.state.value.email)
    }

    @Test
    fun `each newsletter try carries the bot check and starts it again`() = onMain(user = null) { t ->
        val vm = t.newsletter(key = "0xKEY")
        vm.edit("a@x.test")
        vm.subscribeNow()
        assertTrue(t.calls(NEWS).isEmpty())
        assertNotNull(vm.botCheck.state.value.problem)
        vm.botCheck.passed("t1")
        t.on(NEWS) { TestApi.error(400, "TURNSTILE_FAILED", "The bot check failed. Try again.") }
        vm.subscribeNow()
        assertEquals("The bot check failed. Try again.", vm.state.value.notice)
        assertNull(vm.botCheck.token)
        vm.botCheck.passed("t2")
        t.on(NEWS) { accepted }
        vm.subscribeNow()
        assertEquals(listOf(true, true), t.calls(NEWS).zip(listOf("t1", "t2")).map { (call, token) -> "\"turnstileToken\":\"$token\"" in call.body })
        assertTrue(vm.state.value.sent)
    }

    @Test
    fun `a bad address is on its field`() = onMain(user = null) { t ->
        val vm = t.newsletter()
        for (bad in listOf("nope", "é".repeat(130) + "@x.test")) {
            vm.edit(bad)
            vm.subscribeNow()
            assertEquals("Enter a valid email address.", vm.state.value.problem)
        }
        assertTrue(t.calls(NEWS).isEmpty())
        vm.edit("a@b")
        assertNull(vm.state.value.problem)
        t.on(NEWS) { TestApi.error(400, "VALIDATION_FAILED", "Not that one.") }
        vm.subscribeNow()
        assertEquals("Not that one.", vm.state.value.problem)
        assertNull(vm.state.value.notice)
    }

    // Valuation

    @Test
    fun `an estimate is asked for in whole numbers`() = onMain(user = null) { t ->
        t.on("/api/v1/categories") { TestApi.json("""{"categories":[{"category":"analytics","label":"Analytics","intro":"","listings":3}]}""") }
        t.on(ESTIMATE) { result }
        val vm = t.valuation()
        eventually { vm.state.value.categories == listOf("analytics" to "Analytics") }
        vm.type(draft(mrr = "$1,234.56", growth = "50"))
        vm.chooseCategory("analytics")
        assertTrue(vm.estimateNow())
        assertEquals(
            """{"ttmRevenueCents":0,"mrrCents":123456,"growthBps":5000,"monthlyChurnBps":300,"profitMarginBps":2500,"ageMonths":24,""" +
                """"ownerHoursPerWeek":20,"topCustomerShareBps":1500,"category":"analytics","revenueVerified":false}""",
            t.calls(ESTIMATE).single().body,
        )
        assertEquals(33_600_000L, vm.state.value.estimate?.result?.midCents)
    }

    @Test
    fun `nothing is asked with a problem, which goes once edited`() = onMain(user = null) { t ->
        val vm = t.valuation()
        vm.type(draft(churn = "", age = ""))
        assertFalse(vm.estimateNow())
        assertTrue(t.calls(ESTIMATE).isEmpty())
        assertEquals(ValuationField.Churn, vm.state.value.firstProblem)
        vm.edit(ValuationField.Churn, "3")
        assertEquals(ValuationField.AgeMonths, vm.state.value.firstProblem)
    }

    @Test
    fun `a refused estimate says why and needs a new bot check`() = onMain(user = null) { t ->
        val vm = t.valuation(key = "0xKEY")
        vm.type(draft())
        assertFalse(vm.estimateNow())
        assertTrue(t.calls(ESTIMATE).isEmpty())
        vm.estimateCheck.passed("t1")
        t.on(ESTIMATE) { TestApi.error(400, "TURNSTILE_FAILED", "The bot check failed. Try again.") }
        assertFalse(vm.estimateNow())
        assertEquals("The bot check failed. Try again.", vm.state.value.notice)
        assertNull(vm.estimateCheck.token)
        assertFalse(vm.state.value.estimating)
    }

    @Test
    fun `the report is about the estimate shown`() = onMain(user = null) { t ->
        t.on(ESTIMATE) { result }
        val vm = t.valuation()
        vm.sendReportNow()
        assertTrue(t.calls(REPORT).isEmpty())
        vm.type(draft(mrr = "5000"))
        vm.estimateNow()
        vm.edit(ValuationField.Mrr, "9000") // Changed, but not estimated again.
        vm.editEmail("nope")
        vm.sendReportNow()
        assertEquals("Enter a valid email address.", vm.state.value.report.problem)

        vm.editEmail(" a@x.test ")
        t.on(REPORT) { MockResponse(code = 504) }
        vm.sendReportNow()
        assertEquals(ValuationViewModel.UNCONFIRMED, vm.state.value.report.notice)
        assertEquals(1, t.calls(REPORT).size)

        t.on(REPORT) { accepted }
        vm.sendReportNow()
        val body = t.calls(REPORT).last().body
        assertTrue(body, body.startsWith("""{"email":"a@x.test","consentMarketing":false,"inputs":{""") && "\"mrrCents\":500000" in body)
        assertEquals("a@x.test", vm.state.value.report.sentTo)

        // Another estimate can have its own report.
        vm.estimateNow()
        assertNull(vm.state.value.report.sentTo)
    }

    @Test
    fun `what was typed survives the process ending`() = onMain(user = null) { t ->
        val saved = SavedStateHandle()
        val before = t.valuation(saved)
        before.type(draft())
        before.chooseCategory("analytics")
        before.setVerified(true)
        before.editEmail("a@x.test")
        before.setConsent(true)
        val after = t.valuation(saved)
        assertEquals(before.state.value.draft.inputs(), after.state.value.draft.inputs())
        assertEquals(ReportForm("a@x.test", consent = true), after.state.value.report)
        val mail = SavedStateHandle()
        t.newsletter(mail).edit("a@x")
        assertEquals("a@x", t.newsletter(mail).state.value.email)
    }

    @Test
    fun `signing in keeps a form, and leaving empties it`() = onMain(user = null) { t ->
        val saved = SavedStateHandle()
        val vm = t.valuation(saved)
        vm.type(draft())
        t.signIn("u1")
        eventually { saved.get<String>("form.owner") == "u1" }
        assertTrue(vm.state.value.draft.hasEntries)
        val gate = Gate()
        t.on(ESTIMATE) { gate.hold(); result }
        val slow = async { vm.estimateNow() }
        gate.awaitReached()
        t.switchTo("u2")
        eventually { !vm.state.value.hasEntries }
        gate.open()
        assertFalse(slow.await())
        assertNull(vm.state.value.estimate)
        assertFalse(t.valuation(saved).state.value.hasEntries)
    }
}
