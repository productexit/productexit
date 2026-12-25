package com.productexit.app.feature.listing

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.TestApi
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.UploadFile
import com.productexit.app.eventually
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.Watches
import com.productexit.app.ui.ListingRef
import java.io.File
import java.net.UnknownHostException
import java.util.Locale
import kotlinx.coroutines.flow.MutableStateFlow
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

private const val REF = "20000104-0000-4000-8000-000000000104"
private const val LISTING = "/api/v1/listings/$REF"
private const val ROOM = "$LISTING/data-room"

/** Ports the iPhone app's `ListingPageModelTests`, `DataRoomTests`, `ListingReportTests` and `SellerQuestionTests`. */
class ListingViewModelTest {
    @get:Rule val main = MainThread()
    @get:Rule val folder = TemporaryFolder()

    private val currency = MutableStateFlow<String?>(null)

    private class FakeWatches : Watches {
        override val ids = MutableStateFlow(emptySet<String>())
        var refuse = false
        override suspend fun set(listingId: String, watching: Boolean) {
            if (refuse) throw ApiException.Network(UnknownHostException())
        }
    }

    private val watches = FakeWatches()

    private fun save(name: String, bytes: ByteArray): File = File(folder.newFolder(), name).apply { writeBytes(bytes) }

    private suspend fun TestApi.page(ref: ListingRef = ListingRef(REF), visits: Visits = Visits()): ListingViewModel {
        val api = ListingApi(api, { currency.value }, { listOf("USD", "EUR") })
        return onMain { ListingViewModel(ref, api, watches, visits, session.state.person(), currency, ::save) }
    }

    private suspend fun ListingViewModel.awaitLoaded() = eventually("${page.value}") { page.value is Loadable.Loaded }
    private fun TestApi.listing(viewer: String = viewer()) = answer(LISTING, listingReply("fixed-buyer") { json("viewer", viewer) })
    private fun TestApi.queries(path: String = LISTING) = calls(path).map { it.query.orEmpty() }

    // Visits

    @Test
    fun `only the first load counts, and a share token goes with every one`() = signedIn {
        listing()
        val visits = Visits()
        val model = page(ListingRef(REF, share = "tok/en", src = "email"), visits)
        model.awaitLoaded()
        onMain { model.refresh() }
        eventually { queries().size == 2 }
        page(ListingRef(REF, share = "tok/en", src = "email"), visits).awaitLoaded()
        assertEquals("share=tok%2Fen&src=email", queries().first())
        assertEquals(listOf("share=tok%2Fen&view=0", "share=tok%2Fen&view=0"), queries().drop(1))
    }

    @Test
    fun `a listing opened in the app is an internal visit`() = signedIn {
        listing()
        page().awaitLoaded()
        assertEquals("ref=internal", queries().first())
        answer("/api/v1/listings/saas-business-20000104", listingReply("fixed-buyer"))
        page(ListingRef("saas-business-20000104")).awaitLoaded()
        assertEquals("", queries("/api/v1/listings/saas-business-20000104").first())
    }

    @Test
    fun `a first load that failed leaves the next to count`() = signedIn {
        fails(LISTING, 503)
        val model = page()
        eventually { model.page.value is Loadable.Failed }
        listing()
        onMain { model.refresh(pulled = true) }
        model.awaitLoaded()
        assertEquals(listOf("ref=internal", "ref=internal"), queries())
    }

    @Test
    fun `another currency is asked for only when the server has it`() = signedIn {
        listing()
        currency.value = "EUR"
        val model = page()
        model.awaitLoaded()
        assertTrue("currency=EUR" in queries().last())
        onMain { currency.value = "CHF" }
        eventually { queries().size == 2 }
        assertEquals("view=0", queries().last())
    }

    // Coming and going

    @Test
    fun `a listing removed while it was open says so`() = signedIn {
        listing()
        val model = page()
        model.awaitLoaded()
        on(LISTING) { TestApi.error(404, "NOT_FOUND", "Listing not found.") }
        onMain { model.refresh() }
        eventually { (model.page.value as? Loadable.Failed)?.gone == true }
        assertEquals("It may have been sold or taken down.", ListingViewModel.missingText("Listing not found."))
        assertEquals("It was moved. It may have been sold or taken down.", ListingViewModel.missingText("It was moved."))
    }

    @Test
    fun `a failed refresh keeps the page`() = signedIn {
        listing()
        val model = page()
        model.awaitLoaded()
        fails(LISTING, 500, message = "Something went wrong.")
        onMain { model.refresh(pulled = true) }
        eventually { (model.page.value as Loadable.Loaded).refreshError == "Something went wrong." }
        assertFalse((model.page.value as Loadable.Loaded).refreshing)
    }

    @Test
    fun `somebody else signing in reads it again, and the first person's room goes`() = signedIn {
        listing()
        answer(ROOM, fixture("data-room"))
        val model = page()
        eventually { (model.room.value as? Loadable.Loaded)?.value != null }
        on(LISTING) { seen -> TestApi.json(listingReply("fixed-buyer") { if (seen.auth == null) putNull("viewer") else json("viewer", viewer()) }) }
        fails(ROOM, 404)
        session.signOut()
        eventually { (model.page.value as? Loadable.Loaded)?.value?.viewer == null && model.page.value is Loadable.Loaded }
        assertTrue("signed out has no data room", model.room.value == Loadable.Loading)
        val asked = calls(ROOM).size
        signIn("bob")
        eventually { (model.room.value as? Loadable.Failed)?.gone == true }
        assertEquals(asked + 1, calls(ROOM).size)
    }

    @Test
    fun `the seller is never asked for a data room`() = signedIn {
        listing("""{"isSeller":true,"watching":false}""")
        page().awaitLoaded()
        assertTrue(calls(ROOM).isEmpty())
    }

    // The heart and the export

    @Test
    fun `the heart turns at once, and back when it is refused`() = signedIn {
        listing()
        val model = page()
        model.awaitLoaded()
        onMain { model.setWatching(true) }
        assertEquals(true, model.watching.value)
        watches.refuse = true
        onMain { model.setWatching(false) }
        eventually { model.notice.value != null }
        assertNull(model.watching.value)
    }

    @Test
    fun `figures are saved as a file, for members`() = signedIn {
        listing()
        val model = page()
        model.awaitLoaded()
        fails("$LISTING/metrics.csv", 403, "MEMBERSHIP_REQUIRED", "Join for $29.")
        onMain { model.exportFigures() }
        eventually { model.export.value.problem == "This needs a Pro membership." }
        on("$LISTING/metrics.csv") { MockResponse.Builder().body("month,mrr\n").build() }
        onMain { model.exportFigures() }
        eventually { model.export.value.ready != null }
        val ready = model.export.value.ready!!
        assertTrue(ready.file.name, ready.file.name.endsWith("-metrics.csv"))
        assertEquals("month,mrr\n", ready.file.readText())
    }

    // The data room

    private suspend fun TestApi.dataRoom(saved: SavedStateHandle = SavedStateHandle()): DataRoomViewModel {
        answer(ROOM, fixture("data-room"))
        val model = onMain { DataRoomViewModel(REF, listingApi(api), ::save, session.state.person(), Draft(saved)) }
        eventually { model.page.value is Loadable.Loaded }
        return model
    }

    private val financials = "eea9f43d-c190-45d4-ad87-3aefd65fc11d"
    private val metrics = "82d378ca-7d18-42a6-bffc-21647845e9fa"
    private fun filePath(id: String) = "/api/v1/data-room/files/$id"

    @Test
    fun `a view-only file stays in the app, and others are downloads`() = signedIn {
        val model = dataRoom()
        on(filePath(financials)) { MockResponse.Builder().body("%PDF-1.7").build() }
        on(filePath(metrics)) { MockResponse.Builder().body("a,b").build() }
        onMain { model.open(financials, "pl", "application/pdf") }
        eventually { model.state.value.ready != null }
        assertEquals("pl.pdf", model.state.value.ready?.file?.name)
        assertEquals("application/pdf", model.state.value.ready?.contentType)
        assertEquals("download=1", queries(filePath(financials)).single())
        onMain { model.shown(); model.open(metrics, "metrics.csv", "text/csv") }
        eventually { model.state.value.viewing != null }
        assertNull(model.state.value.ready)
        assertEquals("", queries(filePath(metrics)).single())
        val file = model.state.value.viewing!!.file.file
        onMain { model.closeViewer() }
        assertFalse("nothing is left of it", file.exists())
        assertTrue("one the room doesn't list", model.isViewOnly("other"))
    }

    @Test
    fun `a folder that became view only says so and is read again`() = signedIn {
        val model = dataRoom()
        fails(filePath(financials), 403, "VIEW_ONLY", "No.")
        onMain { model.open(financials, "pl.pdf", "application/pdf") }
        eventually { model.state.value.notice == "This folder is view only: downloading and sharing are turned off." }
        eventually { calls(ROOM).size == 2 }
    }

    @Test
    fun `questions are checked, sent once, and kept through a restart`() = signedIn {
        val saved = SavedStateHandle()
        val model = dataRoom(saved)
        val ask = "$ROOM/questions"
        onMain { model.startAsking(); model.ask() }
        assertEquals("Type your question.", model.state.value.questionProblem)
        onMain { model.setQuestion("é".repeat(4001)) }
        assertEquals(4000, model.state.value.question.length)
        assertEquals("4,000 of 4,000", DataRoomViewModel.count(model.state.value.question, Locale.US))
        onMain { model.setQuestion(" Who hosts it? ") }
        assertEquals(" Who hosts it? ", dataRoom(saved).state.value.question)
        fails(ask, 400, "OBJECTIONABLE_CONTENT", "Remove the offensive language.")
        onMain { model.ask() }
        eventually { model.state.value.questionProblem == "Remove the offensive language." && !model.state.value.sending }
        val gate = held(ask) { TestApi.json(fixture("data-room"), 201) }
        onMain { model.ask() }
        gate.awaitReached()
        onMain { model.ask() }
        gate.open()
        eventually { model.state.value.done == "Question sent to the seller." }
        assertEquals(2, calls(ask).size)
        assertEquals("Who hosts it?", bodies(ask).last().text("question"))
        assertFalse(model.state.value.asking)
    }

    @Test
    fun `a question whose answer was lost is looked for in the room`() = signedIn {
        val model = dataRoom()
        fails("$ROOM/questions", 502)
        onMain { model.setQuestion("Who hosts it?"); model.ask() }
        eventually { model.state.value.notice == "Your question didn't go through. You can send it again." && !model.state.value.sending }
        answer(ROOM, """{"room":{"canAsk":true,"folders":[],"questions":[{"id":"q1","question":"Who hosts it?","status":"open","createdAt":"2026-12-21T09:00:00Z"}]}}""")
        onMain { model.ask() }
        eventually { model.state.value.done == "Question sent to the seller." }
    }

    @Test
    fun `closing a question that is gone reads the room again`() = signedIn {
        val model = dataRoom()
        onMain { model.close("q1") } // the fake server knows no such path
        eventually { calls(ROOM).size == 2 && model.state.value.closing == null }
        assertNull(model.state.value.notice)
        assertTrue(model.page.value is Loadable.Loaded)
    }

    @Test
    fun `files get a name and a type a viewer understands`() {
        val pdf = "%PDF-1.7".toByteArray()
        assertEquals("report.pdf", fileName("report", "", pdf))
        assertEquals("report.csv", fileName("report", "text/csv", pdf))
        assertEquals("report.docx", fileName("report.docx", "application/pdf", pdf))
        assertEquals("application/pdf", contentType("report", "application/octet-stream", pdf))
        assertEquals("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", contentType("a.xlsx", "", byteArrayOf(0x50, 0x4B, 3, 4)))
        assertEquals("image/jpeg", contentType("a.JPEG", "", byteArrayOf()))
        assertEquals("32 KB", sizeText(31_977, Locale.US))
        assertEquals("1 MB", sizeText(999_999, Locale.US))
        assertEquals("9.5 MB", sizeText(9_500_000, Locale.US))
    }

    // Reporting

    @Test
    fun `a report sends the reason and the details, once`() = signedIn {
        val path = "$LISTING/report"
        val model = onMain { ReportViewModel(REF, listingApi(api), session.state.person(), Draft(SavedStateHandle())) }
        eventually { model.state.value.detail.isEmpty() }
        kotlinx.coroutines.delay(50) // the person is known
        onMain { model.setDetail("a".repeat(2001)); model.submit() }
        assertEquals("Use at most 2,000 characters.", model.state.value.problem)
        fails(path, 409, "CONFLICT", "Already.")
        onMain { model.setReason(ReportReason.Ip); model.setDetail(" Copied. "); model.submit(); model.submit() }
        eventually { model.state.value.notice == "You've already reported this listing." }
        assertEquals(1, calls(path).size)
        done(path)
        onMain { model.submit() }
        eventually { model.state.value.sent }
        assertEquals("ip", bodies(path).last().text("reason"))
        assertEquals("Copied.", bodies(path).last().text("detail"))
    }

    // Asking the seller

    private val conversations = "$LISTING/conversations"

    private suspend fun TestApi.question(saved: SavedStateHandle = SavedStateHandle()): AskSellerViewModel {
        val model = onMain { AskSellerViewModel(REF, listingApi(api), session.state.person(), Draft(saved)) }
        kotlinx.coroutines.delay(50) // the person is known
        return model
    }

    @Test
    fun `a question opens its conversation, and a double tap sends one`() = signedIn {
        val gate = held(conversations) { TestApi.json("""{"conversationId":"c1","messageId":"m1"}""", 201) }
        val model = question()
        onMain { model.setText("Is it still for sale?"); model.send() }
        gate.awaitReached()
        onMain { model.send(); model.setText("changed") }
        gate.open()
        eventually { model.state.value.conversationId == "c1" }
        assertEquals(1, calls(conversations).size)
        assertTrue("Is it still for sale?" in calls(conversations).single().body)
        assertFalse(model.state.value.hasDraft)
    }

    @Test
    fun `a question whose answer was lost points to where it may be, with the draft kept`() = signedIn {
        fails(conversations, 502)
        answer("/api/v1/me/conversations", """{"conversations":[{"id":"c9","listingId":"$REF","role":"seller"},{"id":"c2","listingId":"$REF","role":"buyer"}]}""")
        val model = question()
        onMain { model.setText("Hello"); model.send() }
        eventually { model.state.value.unconfirmed }
        assertEquals("c2", model.state.value.conversationId)
        assertEquals("We couldn't confirm it was sent. Check the conversation before you send it again.", model.state.value.problem)
        assertEquals("Hello", model.state.value.text)
        answer("/api/v1/me/conversations", """{"conversations":[]}""")
        onMain { model.send() }
        eventually { model.state.value.problem == "We couldn't confirm it was sent. Look in your Inbox before you send it again." }
        assertNull(model.state.value.conversationId)
        fails(conversations, 403, "USER_BLOCKED", "You can't message this person.")
        onMain { model.send() }
        eventually { model.state.value.problem == "You can't message this person." }
        assertFalse(model.state.value.unconfirmed)
    }

    @Test
    fun `at most five files, and those left out are named`() = signedIn {
        val model = question()
        fun file(name: String) = PickedFile.Read(UploadFile(name, "text/plain", byteArrayOf(1)))
        onMain { model.add(4) { i, _ -> file("$i.txt") } }
        eventually { model.state.value.files.size == 4 }
        onMain {
            model.add(3) { i, wanted ->
                if (!wanted) PickedFile.Refused("late$i.txt", PickedFile.Refusal.OverLimit) else file("ok.txt")
            }
        }
        eventually { model.state.value.files.size == 5 }
        assertEquals(
            "2 files weren't added. \"late1.txt\" and \"late2.txt\" weren't added: a message can have up to 5 files.", model.state.value.fileProblem,
        )
        assertEquals("\"a.mov\" is larger than 10 MB.", refusalText(listOf(PickedFile.Refused("a.mov", PickedFile.Refusal.TooLarge))))
        onMain { model.setText("a".repeat(4001)) }
        assertFalse(model.state.value.canSend)
        assertEquals(-1, model.state.value.remaining)
    }
}
