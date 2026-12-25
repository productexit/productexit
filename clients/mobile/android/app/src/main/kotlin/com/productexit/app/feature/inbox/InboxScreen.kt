package com.productexit.app.feature.inbox

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.productexit.app.feature.common.Avatar
import com.productexit.app.feature.common.Badge
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.Tone
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.ThreadRoute
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay

/** How often the list on screen is read again. */
private val POLL = 20.seconds

/** @param startWithActivity whether it opens on Activity rather than Messages. */
@Composable
fun InboxScreen(vm: InboxViewModel, unread: UnreadCounts, startWithActivity: Boolean, modifier: Modifier = Modifier) {
    val state by vm.state.collectAsStateWithLifecycle()
    val counts by unread.counts.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val lifecycle = LocalLifecycleOwner.current
    var activity by rememberSaveable { mutableStateOf(startWithActivity) }

    // Only while it is on screen and the app is in front.
    LaunchedEffect(vm, lifecycle, activity) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            while (true) {
                vm.load(activity)
                delay(POLL)
            }
        }
    }

    Column(modifier) {
        PrimaryTabRow(if (activity) 1 else 0) {
            Tab(!activity, { activity = false }, text = { Text(counted("Messages", counts.messages)) })
            Tab(activity, { activity = true }, text = { Text(counted("Activity", counts.activity)) })
        }
        if (activity) {
            Rows(
                state.activity, { vm.refresh(activity = true) },
                "Nothing yet", "Offers, bids, NDAs, deals and listings you watch show up here once something happens.",
            ) { rows ->
                item {
                    Column(Modifier.fillMaxWidth().padding(horizontal = 12.dp), horizontalAlignment = Alignment.End) {
                        TextButton(
                            vm::markAllRead, Modifier.heightIn(min = 48.dp),
                            enabled = !state.marking && (counts.activity > 0 || rows.any { it.isUnread }),
                        ) { Text("Mark all read") }
                        ErrorText(state.markProblem, Modifier.fillMaxWidth())
                    }
                }
                items(rows, { it.id }) { item ->
                    ActivityRow(item) {
                        vm.opened(item)
                        navigator.openPath(item.link)
                    }
                    HorizontalDivider()
                }
                item {
                    when {
                        state.moreError != null -> InlineError(state.moreError.orEmpty(), vm::loadMore, Modifier.padding(16.dp))
                        state.cursor != null -> {
                            LaunchedEffect(state.cursor) { vm.loadMore() }
                            Loading(Modifier.fillMaxWidth().padding(16.dp))
                        }
                    }
                }
            }
        } else {
            Rows(
                state.conversations, { vm.refresh(activity = false) },
                "No conversations yet", "Open a listing and choose Message the seller to ask a question. Replies come here.",
            ) { rows ->
                items(rows, { it.id }) { row ->
                    ConversationRow(row) { navigator.go(ThreadRoute(row.id)) }
                    HorizontalDivider()
                }
            }
        }
    }
}

private fun counted(label: String, unread: Int) = if (unread == 0) label else "$label ($unread)"

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun <T> Rows(
    state: Loadable<List<T>>,
    onRefresh: () -> Unit,
    emptyTitle: String,
    emptyText: String,
    content: LazyListScope.(List<T>) -> Unit,
) = LoadableContent(state, onRefresh) { rows ->
    val loaded = state as? Loadable.Loaded
    PullToRefreshBox(loaded?.refreshing == true, onRefresh, Modifier.fillMaxSize()) {
        LazyColumn(Modifier.fillMaxSize()) {
            loaded?.refreshError?.let { item { ErrorText("This may be out of date. $it", Modifier.padding(horizontal = 20.dp)) } }
            if (rows.isEmpty()) item { Message(emptyTitle, emptyText, Modifier.fillParentMaxSize()) } else content(rows)
        }
    }
}

@Composable
private fun ConversationRow(row: ConversationSummary, onClick: () -> Unit) {
    val core = LocalCore.current
    val unread = row.unreadCount > 0
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val time = messageTime(row.lastMessageAt)
    val spoken = "${row.other.displayName}, about ${row.listingName}${if (unread) ", ${row.unreadCount} unread" else ""}. ${row.preview}. $time"
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).clearAndSetSemantics {
            contentDescription = spoken
            onClick { onClick(); true }
        }.padding(horizontal = 20.dp, vertical = 12.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Avatar(row.other.displayName, core.imageUrl(row.other.avatarUrl))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                Text(row.other.displayName, fontWeight = if (unread) FontWeight.Bold else FontWeight.Medium)
                Text(time, style = MaterialTheme.typography.bodySmall, color = muted)
            }
            Text(row.listingName, style = MaterialTheme.typography.bodyMedium, color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    row.preview, Modifier.weight(1f), if (unread) Color.Unspecified else muted, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.bodyMedium, fontWeight = if (unread) FontWeight.Bold else FontWeight.Normal,
                )
                if (unread) Badge("${row.unreadCount}", Tone.Brand)
            }
        }
    }
}

@Composable
private fun ActivityRow(item: ActivityItem, onClick: () -> Unit) {
    val time = messageTime(item.createdAt)
    val spoken = (if (item.isUnread) "Unread: " else "") + item.title + (if (item.body.isEmpty()) "" else ". ${item.body}") + ". $time"
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).clearAndSetSemantics {
            contentDescription = spoken
            onClick { onClick(); true }
        }.padding(horizontal = 20.dp, vertical = 12.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(Modifier.padding(top = 7.dp).size(8.dp).background(if (item.isUnread) MaterialTheme.colorScheme.primary else Color.Transparent, CircleShape))
        Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(item.title, fontWeight = if (item.isUnread) FontWeight.Bold else FontWeight.Medium)
            if (item.body.isNotEmpty()) {
                Text(item.body, color = muted, style = MaterialTheme.typography.bodyMedium, maxLines = 3, overflow = TextOverflow.Ellipsis)
            }
            Text(time, style = MaterialTheme.typography.bodySmall, color = muted)
        }
    }
}
