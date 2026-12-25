package com.productexit.app.feature.inbox

import com.productexit.app.Gate
import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.blocks.done
import com.productexit.app.feature.blocks.onMain
import com.productexit.app.feature.blocks.switchTo
import com.productexit.app.feature.common.Loadable
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val LIST = "/api/v1/me/conversations"
private const val UNREAD = "/api/v1/me/conversations/unread"
private const val ACTIVITY = "/api/v1/me/notifications"
private const val READ = "/api/v1/me/notifications/read"
private const val COUNT = "/api/v1/me/notifications/unread-count"

private fun item(id: String, read: Boolean = false) = """
    {"id":"$id","kind":"offer_countered","title":"Your offer has a reply","body":"Sam countered","link":"/listings/x-20000102",
     "readAt":${if (read) "\"2026-12-20T10:00:00Z\"" else "null"},"createdAt":"$TIME"}
"""

private fun page(vararg items: String, next: String = "") =
    TestApi.json("""{"notifications":[${items.joinToString(",")}],"nextCursor":"$next"}""")

private fun count(count: Int) = TestApi.json("""{"count":$count}""")

class InboxTest {
    private val readThreads = MutableSharedFlow<String>(extraBufferCapacity = 8)
    private val foreground = MutableStateFlow(false)

    private fun TestApi.unread() = UnreadCounts(api, session, scope, foreground, every = 10.minutes)
    private fun TestApi.inbox(unread: UnreadCounts = unread()) =
        InboxViewModel("u1", MessagesApi(api), ActivityApi(api), unread, session, readThreads)

    private val InboxViewModel.rows get() = (state.value.conversations as? Loadable.Loaded)?.value
    private val InboxViewModel.items get() = (state.value.activity as? Loadable.Loaded)?.value

    private fun TestApi.counts(messages: Int, activity: Int) {
        on(UNREAD) { count(messages) }
        on(COUNT) { count(activity) }
    }

    // Messages

    @Test
    fun `the list, and a conversation read on its own screen`() = onMain { t ->
        t.on(LIST) { inbox(summary("c1", unread = 2), summary("c2", role = "seller", last = ""), summary("c3", unread = 1, role = "agent")) }
        val unread = t.unread()
        val vm = t.inbox(unread)
        vm.load(activity = false)
        assertEquals(listOf("Is it still for sale?", "Sent a file", "Is it still for sale?"), vm.rows?.map { it.preview })
        assertEquals(ConversationRole.Unknown, vm.rows?.get(2)?.role)
        eventually { unread.counts.value.messages == 2 }
        readThreads.emit("c1")
        eventually { vm.rows?.first()?.unreadCount == 0 }
        assertEquals(1, vm.rows?.get(2)?.unreadCount)
    }

    @Test
    fun `a first load that fails can be retried, and a failed reload keeps the list`() = onMain { t ->
        t.on(LIST) { TestApi.error(500, "INTERNAL", "Oops.") }
        val vm = t.inbox()
        vm.load(activity = false)
        assertEquals(Loadable.Failed("Oops."), vm.state.value.conversations)
        t.on(LIST) { inbox(summary()) }
        vm.load(activity = false)
        assertEquals(1, vm.rows?.size)
        t.on(LIST) { TestApi.error(500, "INTERNAL", "Oops.") }
        vm.load(activity = false)
        assertEquals(1, vm.rows?.size)
        assertEquals("Oops.", (vm.state.value.conversations as Loadable.Loaded).refreshError)
    }

    @Test
    fun `nothing of an inbox stays for the next person`() = onMain { t ->
        t.on(LIST) { inbox(summary(unread = 1)) }
        t.on(ACTIVITY) { page(item("n1")) }
        t.counts(1, 1)
        val vm = t.inbox()
        vm.load(activity = false)
        vm.load(activity = true)
        t.switchTo("u3")
        eventually { vm.state.value == InboxState() }
        vm.load(activity = false)
        assertNull(vm.rows)
        assertEquals(1, t.calls(LIST).size)
    }

    // Activity

    @Test
    fun `activity pages to the end, and a reload keeps the older pages`() = onMain { t ->
        t.counts(0, 1)
        t.on(ACTIVITY) { if ("cursor=cur2" in it.query.orEmpty()) page(item("n2"), item("n3")) else page(item("n1"), item("n2"), next = "cur2") }
        val vm = t.inbox()
        vm.load(activity = true)
        assertEquals(listOf("n1", "n2"), vm.items?.map { it.id })
        val two = listOf(async { vm.loadMoreNow() }, async { vm.loadMoreNow() })
        two.forEach { it.await() }
        assertEquals(listOf("n1", "n2", "n3"), vm.items?.map { it.id })
        assertNull(vm.state.value.cursor)
        assertEquals(1, t.calls(ACTIVITY).count { "cursor" in it.query.orEmpty() })

        t.on(ACTIVITY) { page(item("n0"), item("n1"), next = "cur1") }
        vm.load(activity = true)
        assertEquals(listOf("n0", "n1", "n2", "n3"), vm.items?.map { it.id })
        assertNull(vm.state.value.cursor)

        // So much is new that the pages no longer meet: the rest is loaded again as they scroll.
        t.on(ACTIVITY) { page(item("p1"), item("p2"), next = "curP") }
        vm.load(activity = true)
        assertEquals(listOf("p1", "p2"), vm.items?.map { it.id })
        assertEquals("curP", vm.state.value.cursor)
    }

    @Test
    fun `a next page that fails says why and can be asked for again`() = onMain { t ->
        t.counts(0, 0)
        t.on(ACTIVITY) { if ("cursor" in it.query.orEmpty()) TestApi.error(500, "INTERNAL", "Oops.") else page(item("n1"), next = "cur2") }
        val vm = t.inbox()
        vm.load(activity = true)
        vm.loadMoreNow()
        assertEquals("Oops.", vm.state.value.moreError)
        assertEquals("cur2", vm.state.value.cursor)
        t.on(ACTIVITY) { page(item("n2")) }
        vm.loadMoreNow()
        assertEquals(2, vm.items?.size)
        assertNull(vm.state.value.moreError)
    }

    @Test
    fun `a row is read when opened, once`() = onMain { t ->
        t.counts(0, 2)
        t.on(ACTIVITY) { page(item("n1"), item("n2")) }
        t.on(READ) { t.counts(0, 1); done }
        val unread = t.unread()
        val vm = t.inbox(unread)
        vm.load(activity = true)
        vm.markRead(vm.items!!.first())
        assertEquals(listOf(false, true), vm.items?.map { it.isUnread })
        assertEquals("""{"ids":["n1"]}""", t.calls(READ).single().body)
        eventually { unread.counts.value.activity == 1 }
        vm.opened(vm.items!!.first())
        assertEquals(1, t.calls(READ).size)
    }

    @Test
    fun `mark all read`() = onMain { t ->
        t.counts(0, 2)
        t.on(ACTIVITY) { page(item("n1"), item("n2")) }
        t.on(READ) { TestApi.error(500, "INTERNAL", "Oops.") }
        val unread = t.unread()
        val vm = t.inbox(unread)
        vm.load(activity = true)
        vm.markAllReadNow()
        assertEquals("Oops.", vm.state.value.markProblem)
        assertTrue(vm.items!!.all { it.isUnread })
        t.on(READ) { done }
        vm.markAllReadNow()
        assertNull(vm.state.value.markProblem)
        assertFalse(vm.items!!.any { it.isUnread })
        eventually { unread.counts.value.activity == 0 }
        assertEquals("""{"all":true}""", t.calls(READ).last().body)
    }

    // The badge

    @Test
    fun `one message counts once, and an unread conversation always shows`() {
        assertEquals(1, UnreadCounts.Counts(messages = 1, activity = 1).inbox)
        assertEquals(1, UnreadCounts.Counts(messages = 1, activity = 0).inbox)
        assertEquals(2, UnreadCounts.Counts(messages = 1, activity = 2).inbox)
    }

    @Test
    fun `it loads on sign-in and on return to the app, and is 0 signed out`() = onMain(user = null) { t ->
        t.counts(1, 3)
        foreground.value = true
        val unread = t.unread()
        delay(50)
        assertTrue(t.seen.isEmpty())
        t.signIn("u1")
        eventually { unread.count.value == 3 }
        foreground.value = false
        delay(50)
        t.counts(4, 0)
        foreground.value = true
        eventually { unread.count.value == 4 }
        t.session.signOut()
        eventually { unread.count.value == 0 }
        assertEquals(UnreadCounts.Counts(), unread.counts.value)
        val asked = t.calls(COUNT).size
        unread.load()
        assertEquals(asked, t.calls(COUNT).size)
    }

    @Test
    fun `a failure keeps the last counts`() = onMain { t ->
        t.counts(1, 3)
        val unread = t.unread()
        unread.load()
        t.on(UNREAD) { TestApi.error(500, "INTERNAL") }
        t.on(COUNT) { TestApi.error(500, "INTERNAL") }
        unread.load()
        eventually { unread.count.value == 3 }
        unread.update(activity = 0)
        eventually { unread.count.value == 1 }
    }

    @Test
    fun `an answer for someone who left, or from before a newer one, is dropped`() = onMain { t ->
        t.counts(2, 2)
        val unread = t.unread()
        val gate = Gate()
        t.on(COUNT) { gate.hold(); count(3) }
        val slow = launch { unread.load() }
        gate.awaitReached()
        unread.update(messages = 0, activity = 0)
        gate.open()
        slow.join()
        assertEquals(0, unread.count.value)

        val second = Gate()
        t.on(COUNT) { second.hold(); count(3) }
        val leaving = launch { unread.load() }
        second.awaitReached()
        t.switchTo("u2")
        second.open()
        leaving.join()
        delay(50)
        assertEquals(0, unread.count.value)
        assertNotNull(t.session.current)
    }
}
