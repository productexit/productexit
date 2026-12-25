package com.productexit.app.feature.inbox

import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import androidx.lifecycle.SavedStateHandle
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.UploadFile
import java.io.IOException
import java.net.ConnectException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ComposerTest {
    private val sent = mutableListOf<Pair<String, List<UploadFile>>>()
    private var failure: ApiException? = null
    private var hold: CompletableDeferred<Unit>? = null

    private fun composer(saved: SavedStateHandle = SavedStateHandle()) = Composer(saved) { body, files ->
        sent += body to files
        hold?.await()
        failure?.let { throw it }
    }

    private fun Composer.type(text: String) = edit(TextFieldValue(text, TextRange(text.length)))
    private fun Composer.names() = state.files.map { it.name }

    private fun file(name: String, bytes: Int = 3, size: Long? = bytes.toLong()) =
        PickedFile(name, size, "application/pdf") { ByteArray(bytes) { 7 } }

    private fun unread(name: String, size: Long) = PickedFile(name, size, "video/mp4") { throw AssertionError("$name was read") }

    @Test
    fun `sending takes the words and files, and empties the composer`() = runBlocking {
        val composer = composer()
        composer.type("Is the **domain** included?")
        composer.add(listOf(file("a.pdf"), file("b.pdf", bytes = 5)))
        assertTrue(composer.send())
        val (body, files) = sent.single()
        assertEquals("Is the **domain** included?", body)
        assertEquals(listOf("a.pdf", "b.pdf"), files.map { it.name })
        assertArrayEquals(ByteArray(5) { 7 }, files[1].bytes)
        assertEquals(ComposerState(), composer.state)
    }

    @Test
    fun `a sixth file is refused by name, without reading it`() = runBlocking {
        val composer = composer()
        composer.add((1..5).map { file("f$it.pdf") } + unread("f6.pdf", 3))
        assertEquals((1..5).map { "f$it.pdf" }, composer.names())
        assertEquals("\"f6.pdf\" wasn't added: a message can have up to 5 files.", composer.state.fileProblem)
    }

    @Test
    fun `several refused files are each named`() = runBlocking {
        val composer = composer()
        val tooBig = Composer.MAX_FILE_BYTES + 1L
        composer.add(listOf(unread("big.mov", tooBig), unread("huge.mov", tooBig), file("a.pdf"), file("empty.txt", bytes = 0)))
        assertEquals(listOf("a.pdf"), composer.names())
        assertEquals(
            "3 files weren't added. \"big.mov\" and \"huge.mov\" are larger than 10 MB. \"empty.txt\" is empty.", composer.state.fileProblem,
        )
        composer.add((1..7).map { file("f$it.pdf") })
        assertEquals(5, composer.names().size)
        assertEquals(
            "3 files weren't added. \"f5.pdf\", \"f6.pdf\" and \"f7.pdf\" weren't added: a message can have up to 5 files.",
            composer.state.fileProblem,
        )
    }

    @Test
    fun `ten megabytes fit, and a byte more doesn't even when its size wasn't said`() = runBlocking {
        val composer = composer()
        composer.add(listOf(file("exact.pdf", Composer.MAX_FILE_BYTES)))
        assertNull(composer.state.fileProblem)
        composer.add(listOf(file("big.mov", Composer.MAX_FILE_BYTES + 1, size = null)))
        assertEquals("\"big.mov\" is larger than 10 MB.", composer.state.fileProblem)
        assertEquals(listOf("exact.pdf"), composer.names())
    }

    @Test
    fun `a file that can't be read says so`() = runBlocking {
        val composer = composer()
        composer.add(listOf(PickedFile("a.pdf", 3, "application/pdf") { null }))
        assertEquals("\"a.pdf\" couldn't be read. If it's stored online, check your connection and try again.", composer.state.fileProblem)
        composer.add(listOf(PickedFile("Photo 1.jpg", null, "image/jpeg", unreadable = "Not a photo.") { null }))
        assertEquals("Not a photo.", composer.state.fileProblem)
        assertTrue(composer.names().isEmpty())
    }

    @Test
    fun `a failed send keeps everything, and says when it may have arrived`() = runBlocking {
        val composer = composer()
        composer.type("Written offline")
        composer.add(listOf(file("a.pdf")))
        val offline = ApiException.Network(ConnectException())
        failure = offline
        assertFalse(composer.send())
        assertEquals(offline.message, composer.state.sendProblem)
        failure = ApiException.Network(IOException("timeout"))
        assertFalse(composer.send())
        assertEquals(Composer.UNCONFIRMED, composer.state.sendProblem)
        assertEquals("Written offline", composer.state.input.text)
        assertEquals(listOf("a.pdf"), composer.names())
        failure = ApiException.Http(403, "USER_BLOCKED", "You can't message this person.")
        assertFalse(composer.send())
        assertEquals("You can't message this person.", composer.state.sendProblem)
        failure = null
        assertTrue(composer.send())
        assertEquals(ComposerState(), composer.state)
    }

    @Test
    fun `two taps send once, and nothing changes while it goes`() = runBlocking {
        val composer = composer()
        composer.type("Once")
        val answer = CompletableDeferred<Unit>().also { hold = it }
        val first = async { composer.send() }
        yield()
        assertTrue(composer.state.sending)
        assertFalse(composer.send())
        composer.type("Twice")
        composer.add(listOf(file("late.pdf")))
        assertEquals("Once", composer.state.input.text)
        assertTrue(composer.names().isEmpty())
        answer.complete(Unit)
        assertTrue(first.await())
        assertEquals(1, sent.size)
    }

    @Test
    fun `nothing is sent when empty or too long`() = runBlocking {
        val composer = composer()
        composer.type("   \n")
        assertFalse(composer.state.canSend || composer.state.hasDraft)
        composer.type("  " + "a".repeat(3999) + "😀 ")
        assertTrue(composer.state.canSend)
        assertEquals(0, composer.state.remaining)
        composer.type("a".repeat(4001))
        assertEquals("Messages can be up to 4,000 characters.", composer.state.bodyProblem)
        assertFalse(composer.send())
        composer.type("a".repeat(3500))
        assertNull(composer.state.remaining)
        composer.type("")
        composer.add(listOf(file("only-a-file.pdf")))
        assertTrue(composer.send())
    }

    @Test
    fun `the words come back after the process ends, and it says which files don't`() = runBlocking {
        val saved = SavedStateHandle()
        val before = composer(saved)
        before.type("Half a reply")
        before.add(listOf(file("a.pdf"), file("b.pdf")))
        val after = composer(saved)
        assertEquals("Half a reply", after.state.input.text)
        assertEquals("Attach \"a.pdf\" and \"b.pdf\" again: only your words were kept.", after.state.fileProblem)
        after.clear()
        assertEquals(ComposerState(), composer(saved).state)
    }

    // Formatting

    private fun format(format: MarkdownFormat, text: String, selecting: String?): Pair<String, String> {
        val start = selecting?.let(text::indexOf) ?: text.length
        val result = format.apply(TextFieldValue(text, TextRange(start, start + selecting.orEmpty().length)))
        return result.text to result.text.substring(result.selection.min, result.selection.max)
    }

    @Test
    fun `the bar wraps the selection, or takes its marks away`() {
        assertEquals("make **this** bold" to "this", format(MarkdownFormat.Bold, "make this bold", "this"))
        assertEquals("an *aside*" to "aside", format(MarkdownFormat.Italic, "an aside", "aside"))
        assertEquals("run `make`" to "make", format(MarkdownFormat.Code, "run make", "make"))
        assertEquals("make this bold" to "this", format(MarkdownFormat.Bold, "make **this** bold", "this"))
        assertEquals("our [site](https://)" to "https://", format(MarkdownFormat.Link, "our site", "site"))
        assertEquals("end ****" to "", format(MarkdownFormat.Bold, "end ", null))
    }

    @Test
    fun `italic inside bold keeps the bold`() {
        assertEquals("***bold***" to "bold", format(MarkdownFormat.Italic, "**bold**", "bold"))
        assertEquals("**bold**" to "bold", format(MarkdownFormat.Italic, "***bold***", "bold"))
        assertEquals("*both*" to "both", format(MarkdownFormat.Bold, "***both***", "both"))
        assertEquals("***it***" to "it", format(MarkdownFormat.Bold, "*it*", "it"))
        assertEquals("it" to "it", format(MarkdownFormat.Italic, "*it*", "it"))
    }

    @Test
    fun `lists and quotes mark every line`() {
        val text = "Included:\n\ndomain\ncode"
        assertEquals("Included:\n\n- domain\n- code", format(MarkdownFormat.BulletedList, text, "domain\ncode").first)
        assertEquals("Included:\n\n1. domain\n2. code", format(MarkdownFormat.NumberedList, text, "domain\ncode").first)
        assertEquals("Included:\n\n> domain", format(MarkdownFormat.Quote, "Included:\ndomain", "dom").first)
        assertEquals("- ", format(MarkdownFormat.BulletedList, "", null).first)
    }
}
