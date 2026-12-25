package com.productexit.app.feature.blocks

import android.text.format.DateUtils
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.Avatar
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.Message

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BlockedPeopleScreen(vm: BlockedPeopleViewModel, modifier: Modifier = Modifier) {
    val state by vm.state.collectAsStateWithLifecycle()
    // Somebody may have been blocked on another screen since.
    LifecycleResumeEffect(vm) {
        vm.refresh()
        onPauseOrDispose {}
    }
    Column(modifier) {
        // Above the list, so that they also show when the last person has gone from it.
        val live = Modifier.padding(horizontal = 20.dp, vertical = 8.dp).semantics { liveRegion = LiveRegionMode.Polite }
        state.result?.let { Text(it, live, color = MaterialTheme.colorScheme.primary) }
        ErrorText(state.notice, Modifier.padding(horizontal = 20.dp))
        LoadableContent(state.people, vm::refresh) { people ->
            val loaded = state.people as? Loadable.Loaded
            PullToRefreshBox(loaded?.refreshing == true, vm::refresh, Modifier.fillMaxSize()) {
                LazyColumn(Modifier.fillMaxSize()) {
                    loaded?.refreshError?.let { item { ErrorText("This may be out of date. $it", Modifier.padding(horizontal = 20.dp)) } }
                    if (people.isEmpty()) {
                        item {
                            Message(
                                "You haven't blocked anyone",
                                "To block someone, open their profile, or a conversation with them in your Inbox, tap More and choose Block.",
                                Modifier.fillParentMaxSize(),
                            )
                        }
                    } else {
                        items(people, { it.userId }) { Person(it, it.userId in state.working) { vm.ask(it) } }
                        item {
                            Text(
                                "You and anyone you block can't start new contact with each other.",
                                Modifier.padding(20.dp),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }
    state.asking?.let {
        ConfirmDialog(
            BlockChange.Unblock.question(it.displayName), BlockChange.Unblock.explanation, BlockChange.Unblock.verb,
            onConfirm = vm::confirm, onDismiss = { vm.ask(null) },
        )
    }
}

@Composable
private fun Person(person: BlockedPerson, working: Boolean, onUnblock: () -> Unit) {
    val core = LocalCore.current
    val date = DateUtils.formatDateTime(
        LocalContext.current, person.createdAt.toEpochMilli(),
        DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_SHOW_YEAR or DateUtils.FORMAT_ABBREV_MONTH,
    )
    // Large text leaves no room for the button beside the name, so it wraps under it.
    FlowRow(
        Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            Modifier.semantics(mergeDescendants = true) {},
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Avatar(person.displayName, core.imageUrl(person.avatarUrl))
            Column {
                Text(person.displayName, style = MaterialTheme.typography.bodyLarge)
                Text("Blocked $date", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        TextButton(
            onUnblock,
            Modifier.heightIn(min = 48.dp).semantics {
                contentDescription = if (working) "Unblocking ${person.displayName}" else "Unblock ${person.displayName}"
            },
            enabled = !working,
        ) {
            if (working) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Text(BlockChange.Unblock.verb)
        }
    }
}
