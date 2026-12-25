package com.productexit.app.feature.inbox

import androidx.compose.ui.text.input.TextFieldValue
import androidx.lifecycle.SavedStateHandle
import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.core.net.WireJson
import com.productexit.app.eventually
import com.productexit.app.feature.blocks.BlocksRepository
import com.productexit.app.feature.blocks.done
import com.productexit.app.feature.blocks.onMain
import com.productexit.app.feature.blocks.switchTo
import com.productexit.app.feature.common.Loadable
import java.io.File
import java.time.Instant
import java.time.ZoneOffset
import java.util.Locale
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val PATH = "/api/v1/conversations/c1"

class ThreadTest {
    private val read = mutableListOf<String>()
    private val files = mutableListOf<String>()

    private fun TestApi.thread(owner: String = "u1", saved: SavedStateHandle = SavedStateHandle(), checks: Boolean = true) = ThreadViewModel(
        owner, "c1", MessagesApi(api), session, BlocksRepository(api, session), saved, { checks },
        { name, _ -> files += name; File(name) }, { read += it },
    )

    private val ThreadViewModel.messages get() = state.value.conversation!!.messages
    private fun ThreadViewModel.type(text: String) = composer.edit(TextFieldValue(text))

    @Test
    fun `it is marked read when shown`() = onMain { t ->
        t.on(PATH) { conversation(message("m1", "u2"), unread = 2) }
        t.on("$PATH/read") { done }
        val vm = t.thread()
        vm.load()
        assertEquals(listOf("POST"), t.calls("$PATH/read").map { it.method })
        assertEquals(0, vm.state.value.conversation?.unreadCount)
        assertEquals(listOf("c1"), read)
        t.on(PATH) { conversation(message("m1", "u2")) }
        vm.load()
        assertEquals(1, t.calls("$PATH/read").size)
    }

    @Test
    fun `a conversation that isn't theirs says so, and a failed reload keeps what was there`() = onMain { t ->
        val vm = t.thread()
        vm.load()
        assertEquals(Loadable.Failed("This conversation doesn't exist, or it isn't yours.", gone = true), vm.state.value.thread)
        t.on(PATH) { conversation(message("m1", "u2")) }
        vm.load()
        t.on(PATH) { TestApi.error(500, "INTERNAL", "Oops.") }
        vm.load()
        assertEquals("Oops.", (vm.state.value.thread as Loadable.Loaded).refreshError)
        assertEquals(1, vm.messages.size)
    }

    @Test
    fun `only others' messages can be liked and reported`() = onMain { t ->
        t.on(PATH) { conversation(message("m1", "u1"), message("m2", "u2", likes = 1), message("m3", "u2", removed = true)) }
        t.on("/api/v1/messages/m2/like") { done }
        val vm = t.thread()
        vm.load()
        assertEquals(listOf(false, true, false), vm.messages.map(vm::canLike))
        assertEquals(listOf(false, true, false), vm.messages.map(vm::canReport))
        vm.toggleLike(vm.messages[0])
        vm.toggleLike(vm.messages[2])
        vm.toggleLike(vm.messages[1])
        assertTrue(vm.messages[1].likedByMe)
        assertEquals(2, vm.messages[1].likeCount)
        vm.toggleLike(vm.messages[1])
        assertEquals(1, vm.messages[1].likeCount)
        assertEquals(listOf("PUT", "DELETE"), t.seen.filter { it.path.endsWith("/like") }.map { it.method })
    }

    @Test
    fun `a refused like says why`() = onMain { t ->
        t.on(PATH) { conversation(message("m2", "u2")) }
        t.on("/api/v1/messages/m2/like") { TestApi.error(403, "USER_BLOCKED", "You can't contact this person.") }
        val vm = t.thread()
        vm.load()
        vm.toggleLike(vm.messages[0])
        assertEquals("Couldn't like it. You can't contact this person.", vm.state.value.notice)
        assertFalse(vm.messages[0].likedByMe)
        assertTrue(vm.state.value.liking.isEmpty())
    }

    @Test
    fun `an answer from before a like doesn't take it back`() = onMain { t ->
        t.on(PATH) { conversation(message("m2", "u2")) }
        t.on("/api/v1/messages/m2/like") { done }
        val vm = t.thread()
        vm.load()
        val gate = Gate()
        t.on(PATH) { gate.hold(); conversation(message("m2", "u2")) }
        val poll = launch { vm.load() }
        gate.awaitReached()
        vm.toggleLike(vm.messages[0])
        gate.open()
        poll.join()
        assertTrue(vm.messages[0].likedByMe)
    }

    @Test
    fun `reporting sends a reason and details`() = onMain { t ->
        val path = "/api/v1/messages/m2/report"
        t.on(PATH) { conversation(message("m2", "u2")) }
        t.on(path) { TestApi.error(400, "VALIDATION_FAILED", "Too many reports.") }
        val saved = SavedStateHandle()
        val vm = t.thread(saved = saved)
        vm.load()
        vm.report(vm.messages[0])
        assertEquals("Hello", vm.state.value.report?.preview)
        assertFalse(vm.sendReport())
        assertEquals("Choose a reason.", vm.state.value.report?.reasonProblem)
        vm.editReport(reason = ReportReason.Scam)
        assertNull(vm.state.value.report?.reasonProblem)
        vm.editReport(details = "x".repeat(501))
        assertEquals("Details can be up to 500 characters.", vm.state.value.report?.detailsProblem)
        assertFalse(vm.sendReport())
        assertTrue(t.calls(path).isEmpty())
        vm.editReport(details = "  Asked me to pay outside escrow.  ")

        // The form survives the process ending.
        val again = t.thread(saved = saved)
        again.load()
        assertEquals(vm.state.value.report, again.state.value.report)

        assertFalse(vm.sendReport())
        assertEquals("Too many reports.", vm.state.value.report?.problem)
        t.on(path) { done }
        assertTrue(vm.sendReport())
        assertEquals("""{"reason":"scam","details":"Asked me to pay outside escrow."}""", t.calls(path).last().body)
        assertNull(vm.state.value.report)
        assertFalse(vm.canReport(vm.messages[0]))

        t.on("/api/v1/messages/m3/report") { done }
        t.on(PATH) { conversation(message("m3", "u2")) }
        vm.load()
        vm.report(vm.messages[0])
        vm.editReport(reason = ReportReason.Spam)
        assertTrue(vm.sendReport())
        assertEquals("""{"reason":"spam","details":""}""", t.calls("/api/v1/messages/m3/report").single().body)
    }

    @Test
    fun `a message with only files says when and which`() {
        val files = """{"id":"a1","filename":"deck.pdf","contentType":"application/pdf","sizeBytes":1234567,"previewable":true}"""
        val message = WireJson.decodeFromString<ChatMessage>(message("m2", "u2", body = "", attachments = files))
        assertTrue(message.reportPreview, message.reportPreview.startsWith("Sent ") && message.reportPreview.endsWith(": deck.pdf"))
        val file = message.attachments.single()
        assertEquals("Preview deck.pdf, 1.2 MB", file.spoken)
        assertEquals("Save deck.pdf, 1.2 MB", file.copy(previewable = false).spoken)
        assertFalse(file.copy(contentType = "text/html").opensInViewer)
        assertTrue(file.copy(contentType = "image/png").isImage)
        assertFalse(file.copy(contentType = "image/svg+xml", previewable = false).isImage)
    }

    @Test
    fun `blocking them replaces the composer`() = onMain { t ->
        t.on(PATH) { conversation(message("m1", "u2"), blocked = true) }
        val vm = t.thread()
        vm.load()
        assertEquals(
            "You blocked Sam Lee, so neither of you can send messages here. Unblock them to reply.", vm.state.value.conversation?.blockedLine,
        )
        vm.type("Hello?")
        assertFalse(vm.sendNow())
        assertTrue(t.calls("$PATH/messages").isEmpty())

        t.on("/api/v1/me/blocks/u2") { done }
        t.on(PATH) { conversation(message("m1", "u2")) }
        vm.askToUnblock()
        vm.confirmBlock()
        eventually { vm.state.value.conversation?.blockedLine == null }
        assertEquals(listOf("DELETE"), t.calls("/api/v1/me/blocks/u2").map { it.method })
    }

    @Test
    fun `a reply shows once sent, however often it is tapped`() = onMain { t ->
        val gate = Gate()
        t.on(PATH) { conversation(message("m1", "u2")) }
        t.on("$PATH/messages") {
            gate.hold()
            t.on(PATH) { conversation(message("m1", "u2"), message("m9", "u1", "Yes")) }
            sent
        }
        val vm = t.thread()
        vm.load()
        vm.type("Yes")
        val answer = async { vm.sendNow() }
        gate.awaitReached()
        assertFalse(vm.sendNow())
        gate.open()
        assertTrue(answer.await())
        assertEquals(listOf("m1", "m9"), vm.messages.map { it.id })
        assertEquals("", vm.composer.state.input.text)
        val body = t.calls("$PATH/messages").single().body
        assertTrue(body, "name=\"body\"" in body && "Yes" in body)
    }

    @Test
    fun `after a lost answer the conversation is read again and nothing is resent`() = onMain { t ->
        t.on(PATH) { conversation(message("m1", "u2")) }
        t.on("$PATH/messages") {
            t.on(PATH) { conversation(message("m1", "u2"), message("m9", "u1", "Yes")) }
            MockResponse(code = 504)
        }
        val vm = t.thread()
        vm.load()
        vm.type("Yes")
        assertFalse(vm.sendNow())
        assertEquals(listOf("m1", "m9"), vm.messages.map { it.id })
        assertEquals(Composer.UNCONFIRMED, vm.composer.state.sendProblem)
        assertEquals("Yes", vm.composer.state.input.text)
        assertEquals(1, t.calls("$PATH/messages").size)
    }

    @Test
    fun `an attachment is fetched as the person, once`() = onMain { t ->
        val path = "/api/v1/attachments/a1"
        val file = """{"id":"a1","filename":"deck.pdf","contentType":"application/pdf","sizeBytes":10,"previewable":true}"""
        t.on(PATH) { conversation(message("m1", "u2", attachments = file)) }
        t.on(path) { TestApi.error(404, "NOT_FOUND", "It's gone.") }
        val vm = t.thread()
        vm.load()
        val attachment = vm.messages[0].attachments[0]
        vm.open(attachment)
        eventually { vm.state.value.fileProblem == "deck.pdf couldn't be opened. It's gone." }
        t.on(path) { MockResponse(body = "%PDF") }
        vm.open(attachment)
        vm.open(attachment)
        eventually { vm.state.value.ready != null }
        assertEquals(listOf("deck.pdf"), files)
        assertEquals(2, t.calls(path).size)
        assertEquals("Bearer u1-1", t.calls(path).last().auth)
    }

    @Test
    fun `nothing of a conversation stays for the next person`() = onMain { t ->
        t.on(PATH) { conversation(message("m1", "u2")) }
        val saved = SavedStateHandle()
        val vm = t.thread(saved = saved)
        vm.load()
        vm.type("A draft")
        vm.report(vm.messages[0])
        t.switchTo("u3")
        eventually { vm.state.value == ThreadState() }
        assertEquals(ComposerState(), vm.composer.state)
        assertTrue(saved.keys().all { saved.get<Any>(it) == null })
        vm.load()
        assertEquals(1, t.calls(PATH).size)
    }

    // The buyer's card

    @Test
    fun `the seller sees the buyer's card`() = onMain { t ->
        t.on(PATH) { conversation(role = "seller", buyer = BUYER) }
        val vm = t.thread()
        vm.load()
        assertTrue(vm.state.value.backgroundChecks)
        val buyer = vm.state.value.conversation!!.buyer!!
        val card = BuyerCardText.of(buyer, backgroundChecks = true, Locale.US)
        assertEquals(
            "Company · $50,000–$250,000 · member since 2024 · 2 completed acquisitions on Product Exit · 85% response rate", card.summary,
        )
        assertEquals("4.5 (3 reviews)", card.rating)
        assertEquals(
            listOf("Identity verified" to true, "No background check" to false, "Proof of funds $50k–$250k" to true),
            card.checks.map { it.text to it.met },
        )
        assertEquals(2, BuyerCardText.of(buyer, backgroundChecks = false).checks.size)
    }

    @Test
    fun `a type and tier this version doesn't know are left out`() {
        val json = BUYER.replace("\"company\"", "\"\"").replace("50k_250k", "10m_plus")
        val card = BuyerCardText.of(WireJson.decodeFromString(json), backgroundChecks = false, Locale.US)
        assertTrue(card.summary, card.summary.startsWith("$50,000–$250,000 · member since 2024"))
        assertEquals("Proof of funds", card.checks.last().text)
    }

    @Test
    fun `times read as the inbox says them`() {
        val now = Instant.ofEpochSecond(1_797_704_688) // 19 Dec 2026, 18:24 UTC
        fun time(ago: Long) = messageTime(now.minusSeconds(ago), now, ZoneOffset.UTC, Locale.US)
        assertTrue(time(3600), time(3600).startsWith("Today, 5:24"))
        assertEquals("Yesterday", time(86_400))
        assertEquals("Dec 14", time(86_400 * 5))
        assertEquals("Nov 14, 2025", time(86_400 * 400))
    }
}
