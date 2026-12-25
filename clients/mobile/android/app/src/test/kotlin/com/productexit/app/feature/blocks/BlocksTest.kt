package com.productexit.app.feature.blocks

import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.common.Loadable
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val PATH = "/api/v1/me/blocks"

private fun people(vararg ids: String) = TestApi.json(
    ids.joinToString(",", """{"blocks":[""", "]}") {
        """{"userId":"$it","displayName":"Sam $it","avatarUrl":"","createdAt":"2026-12-19T11:24:48.938114-07:00"}"""
    },
)

class BlocksTest {
    private fun TestApi.repository() = BlocksRepository(api, session)
    private fun TestApi.list(owner: String = "u1") = BlockedPeopleViewModel(owner, repository(), session)
    private val BlockedPeopleViewModel.shown get() = (state.value.people as? Loadable.Loaded)?.value
    private val BlockedPeopleViewModel.ids get() = shown?.map { it.userId }

    // Shared by every screen

    @Test
    fun `the list is read once, and a change is known at once`() = onMain { t ->
        t.on(PATH) { people("b1") }
        t.on("$PATH/b1") { done }
        t.on("$PATH/b2") { done }
        val blocks = t.repository()
        assertTrue(blocks.isBlocked("b1"))
        assertFalse(blocks.isBlocked("b2"))
        blocks.block("b2")
        blocks.unblock("b1")
        assertTrue(blocks.isBlocked("b2"))
        assertFalse(blocks.isBlocked("b1"))
        assertEquals(1, t.calls(PATH).size)
        assertEquals(listOf("DELETE"), t.calls("$PATH/b1").map { it.method })
        assertEquals(listOf("PUT"), t.calls("$PATH/b2").map { it.method })
    }

    @Test
    fun `one person's blocks are never the next one's`() = onMain { t ->
        t.on(PATH) { people("b1") }
        val blocks = t.repository()
        assertTrue(blocks.isBlocked("b1"))
        assertEquals(setOf("b1"), blocks.ids.first())
        t.session.signOut()
        assertFalse(blocks.isBlocked("b1"))
        assertNull(blocks.ids.first())
        t.on(PATH) { people() }
        t.signIn("u2")
        assertFalse(blocks.isBlocked("b1"))
        assertEquals(emptySet<String>(), blocks.ids.first())
    }

    @Test
    fun `after a lost answer the server is asked again`() = onMain { t ->
        t.on(PATH) { people() }
        t.on("$PATH/b1") { TestApi.error(502, "BAD_GATEWAY") }
        val blocks = t.repository()
        assertFalse(blocks.isBlocked("b1"))
        runCatching { blocks.block("b1") }
        t.on(PATH) { people("b1") }
        assertTrue(blocks.isBlocked("b1"))
    }

    // The screen

    @Test
    fun `the row goes only once the server agrees, and two taps send once`() = onMain { t ->
        val gate = Gate()
        t.on(PATH) { people("b1", "b2") }
        t.on("$PATH/b1") { gate.hold(); done }
        val vm = t.list()
        vm.load()
        val first = vm.shown!![0]
        val answer = async { vm.unblock(first) }
        gate.awaitReached()
        assertEquals(listOf("b1", "b2"), vm.ids)
        assertEquals(setOf("b1"), vm.state.value.working)
        assertFalse(vm.unblock(first))
        gate.open()
        assertTrue(answer.await())
        assertEquals(listOf("b2"), vm.ids)
        assertEquals("Sam b1 is unblocked.", vm.state.value.result)
        assertTrue(vm.state.value.working.isEmpty())
        assertEquals(1, t.calls("$PATH/b1").size)
    }

    @Test
    fun `a refusal keeps the row and says why, a lost answer says it may have worked`() = onMain { t ->
        t.on(PATH) { people("b1") }
        val vm = t.list()
        vm.load()
        t.on("$PATH/b1") { TestApi.error(400, "VALIDATION_FAILED", "Not now.") }
        assertFalse(vm.unblock(vm.shown!![0]))
        assertEquals("Sam b1 is still blocked. Not now.", vm.state.value.notice)
        t.on("$PATH/b1") { TestApi.error(502, "BAD_GATEWAY", "Try again.") }
        assertFalse(vm.unblock(vm.shown!![0]))
        assertEquals("Sam b1 may still be blocked. Try again.", vm.state.value.notice)
        assertEquals(listOf("b1"), vm.ids)
    }

    @Test
    fun `an older list doesn't bring them back`() = onMain { t ->
        t.on(PATH) { people("b1", "b2") }
        t.on("$PATH/b1") { done }
        val vm = t.list()
        vm.load()
        val gate = Gate()
        t.on(PATH) { gate.hold(); people("b1", "b2") }
        val refresh = launch { vm.load() }
        gate.awaitReached()
        assertTrue(vm.unblock(vm.shown!![0]))
        gate.open()
        refresh.join()
        assertEquals(listOf("b2"), vm.ids)
        vm.load() // blocked again on the website
        assertEquals(listOf("b1", "b2"), vm.ids)
    }

    @Test
    fun `a failed load can be retried and a failed refresh keeps the list`() = onMain { t ->
        t.on(PATH) { TestApi.error(500, "INTERNAL") }
        val vm = t.list()
        vm.load()
        assertTrue(vm.state.value.people is Loadable.Failed)
        t.on(PATH) { people("b1") }
        vm.load()
        assertEquals(listOf("b1"), vm.ids)
        t.on(PATH) { TestApi.error(500, "INTERNAL", "Oops.") }
        vm.load()
        assertEquals(Loadable.Loaded(vm.shown!!, refreshing = false, refreshError = "Oops."), vm.state.value.people)
    }

    @Test
    fun `nobody else sees the list, and nothing is sent as them`() = onMain { t ->
        t.on(PATH) { people("b1") }
        val vm = t.list()
        vm.load()
        val first = vm.shown!![0]
        t.switchTo("u2")
        eventually { vm.shown == null }
        assertFalse(vm.unblock(first))
        vm.load()
        assertNull(vm.shown)
        assertTrue(t.calls("$PATH/b1").isEmpty())
        assertEquals(1, t.calls(PATH).size)
    }

    // The question

    private fun TestApi.blocking() = Blocking(repository(), session)

    @Test
    fun `what was asked is what is done, once`() = onMain { t ->
        val gate = Gate()
        t.on("$PATH/b1") { gate.hold(); done }
        val blocking = t.blocking()
        assertFalse(blocking.confirm())
        blocking.ask(BlockChange.Block, "b1", "Sam")
        val answer = async { blocking.confirm() }
        gate.awaitReached()
        assertTrue(blocking.state.value.working)
        blocking.ask(BlockChange.Unblock, "b1", "Sam")
        assertFalse(blocking.confirm())
        gate.open()
        assertTrue(answer.await())
        assertEquals(BlockingState(), blocking.state.value)
        assertEquals(listOf("PUT"), t.calls("$PATH/b1").map { it.method })
    }

    @Test
    fun `a failure says whether it may have worked`() = onMain { t ->
        val blocking = t.blocking()
        t.on("$PATH/b1") { TestApi.error(404, "NOT_FOUND", "We couldn't find this person.") }
        blocking.ask(BlockChange.Block, "b1", "Sam")
        assertFalse(blocking.confirm())
        assertEquals(BlockProblem("Sam isn't blocked", "We couldn't find this person."), blocking.state.value.problem)
        t.on("$PATH/b1") { TestApi.error(502, "BAD_GATEWAY", "Oops.") }
        blocking.ask(BlockChange.Block, "b1", "Sam")
        blocking.confirm()
        assertEquals("Sam may not be blocked", blocking.state.value.problem?.title)
    }

    @Test
    fun `an ended session asks them to log in`() = onMain { t ->
        val blocking = t.blocking()
        t.on("$PATH/b1") { TestApi.error(401, "UNAUTHORIZED") }
        t.on(TestApi.REFRESH) { TestApi.error(401, "UNAUTHORIZED") }
        blocking.ask(BlockChange.Block, "b1", "Sam")
        assertFalse(blocking.confirm())
        assertEquals(BlockProblem("Sam isn't blocked", "You've been signed out. Log in, then try again."), blocking.state.value.problem)
    }

    @Test
    fun `nothing is sent as someone else, and its end isn't their problem`() = onMain { t ->
        val blocking = t.blocking()
        blocking.ask(BlockChange.Block, "b1", "Sam")
        t.switchTo("u2")
        assertFalse(blocking.confirm())
        assertTrue(t.calls("$PATH/b1").isEmpty())

        val gate = Gate()
        t.on("$PATH/b1") { gate.hold(); TestApi.error(500, "INTERNAL") }
        blocking.ask(BlockChange.Block, "b1", "Sam")
        val answer = async { blocking.confirm() }
        gate.awaitReached()
        t.switchTo("u3")
        gate.open()
        assertFalse(answer.await())
        assertNull(blocking.state.value.problem)
    }

    @Test
    fun `the words are the website's`() {
        for (part in listOf(
            "message", "make or counter an offer", "bid", "sign an NDA", "ask questions", "be invited", "Open and completed deals", "go on",
            "accepted, declined or withdrawn", "Old conversations stay readable", "won't tell them", "doesn't report",
        )) assertTrue(part, part in BlockChange.Block.explanation)
        assertEquals("Block Sam?", BlockChange.Block.question("Sam"))
    }
}
