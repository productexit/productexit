package com.productexit.app.feature.inbox

import android.content.ActivityNotFoundException
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts.CreateDocument
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Remove
import androidx.compose.material.icons.rounded.Verified
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewModelScope
import com.productexit.app.feature.blocks.BlockDialogs
import com.productexit.app.feature.blocks.BlockMenu
import com.productexit.app.feature.common.Avatar
import com.productexit.app.feature.common.Badge
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone
import com.productexit.app.ui.ListingRoute
import com.productexit.app.ui.LocalNavigator
import java.io.File
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** How often an open conversation is read again. */
private val POLL = 10.seconds

/** One conversation: the listing it's about, the messages, and a reply. */
@Composable
fun ThreadScreen(vm: ThreadViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val lifecycle = LocalLifecycleOwner.current
    val conversation = state.conversation
    var leaving by remember { mutableStateOf(false) }
    val leave = { if (vm.composer.state.hasDraft) leaving = true else navigator.back() }

    // Only while it is on screen and the app is in front.
    LaunchedEffect(vm, lifecycle) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            while (true) {
                vm.load()
                delay(POLL)
            }
        }
    }
    BackHandler(vm.composer.state.hasDraft) { leaving = true }

    SubPage(
        conversation?.other?.displayName ?: "Conversation",
        onBack = leave,
        actions = {
            if (conversation != null) {
                val reportable = conversation.messages.lastOrNull(vm::canReport)
                BlockMenu(
                    vm.blocking, conversation.other.id, conversation.other.displayName, conversation.blockedByMe,
                    onConfirm = vm::confirmBlock,
                    reportLabel = "Report their latest message",
                    report = reportable?.let { { vm.report(it) } },
                )
            }
        },
    ) { modifier ->
        LoadableContent(state.thread, vm::refresh, modifier) {
            Content(it, state, vm, modifier.consumeWindowInsets(WindowInsets.navigationBars).imePadding())
        }
    }

    FileOpening(vm, state)
    state.report?.let { report ->
        ReportDialog(report, { vm.editReport(reason = it) }, { vm.editReport(details = it) }, vm::submitReport, vm::closeReport)
    }
    if (leaving) {
        ConfirmDialog(
            "Leave without sending?", "Your reply won't be kept.", "Discard reply",
            onConfirm = {
                leaving = false
                vm.composer.clear()
                navigator.back()
            },
            onDismiss = { leaving = false }, danger = true, dismiss = "Keep editing",
        )
    }
}

@Composable
private fun Content(conversation: Conversation, state: ThreadState, vm: ThreadViewModel, modifier: Modifier) {
    BoxWithConstraints(modifier) {
        val most = maxHeight * 0.65f
        Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
            Messages(conversation, state, vm, Modifier.weight(1f).fillMaxWidth())
            HorizontalDivider()
            // It scrolls when large text, a short screen or the keyboard leaves too little room.
            Column(
                Modifier.heightIn(max = most).verticalScroll(rememberScrollState()).widthIn(max = 680.dp).fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 8.dp),
            ) {
                val blocked = conversation.blockedLine
                if (blocked == null) {
                    ComposerView(vm.composer, vm.viewModelScope, "Reply", "Write a reply…", "Send", vm::send)
                } else {
                    val working = vm.blocking.state.collectAsStateWithLifecycle().value.working
                    Text(blocked, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                    OutlinedButton(
                        { vm.askToUnblock() },
                        Modifier.padding(top = 8.dp).heightIn(min = 48.dp)
                            .semantics { contentDescription = "Unblock ${conversation.other.displayName}" },
                        enabled = !working,
                    ) { if (working) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Text("Unblock") }
                }
            }
        }
    }
}

/** Newest at the bottom, where it opens, and where it stays when the keyboard comes up. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Messages(conversation: Conversation, state: ThreadState, vm: ThreadViewModel, modifier: Modifier) {
    val loaded = state.thread as? Loadable.Loaded
    val list = rememberLazyListState()
    val scope = rememberCoroutineScope()
    val thumbnails = remember(vm) { Thumbnails(vm::bytes) }
    val newest = conversation.messages.lastOrNull()
    var seen by rememberSaveable { mutableStateOf<String?>(null) }
    var isNew by rememberSaveable { mutableStateOf(false) }

    LaunchedEffect(newest?.id) {
        val before = seen
        seen = newest?.id
        if (before == null || newest == null || before == newest.id) return@LaunchedEffect
        val added = conversation.messages.size - 1 - conversation.messages.indexOfLast { it.id == before }
        // Their own message, or while they're reading the newest: show it. Otherwise say so.
        if (vm.isMine(newest) || list.firstVisibleItemIndex <= added) list.animateScrollToItem(0) else isNew = true
    }
    LaunchedEffect(list) {
        snapshotFlow { list.firstVisibleItemIndex == 0 && list.isScrollInProgress }.collect { if (it) isNew = false }
    }

    Box(modifier) {
        PullToRefreshBox(loaded?.refreshing == true, vm::refresh, Modifier.fillMaxSize()) {
            LazyColumn(
                Modifier.fillMaxSize(),
                state = list,
                contentPadding = PaddingValues(16.dp),
                reverseLayout = true,
                verticalArrangement = Arrangement.spacedBy(14.dp, Alignment.Top),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                items(conversation.messages.asReversed(), { it.id }) { message ->
                    Box(Modifier.widthIn(max = 680.dp)) {
                        MessageRow(
                            message, vm.isMine(message), conversation.other.displayName, vm.canLike(message), vm.canReport(message),
                            liking = message.id in state.liking, opening = state.opening, thumbnails = thumbnails,
                            onLike = { vm.like(message) }, onReport = { vm.report(message) }, onOpen = vm::open,
                        )
                    }
                }
                item("header") {
                    Column(Modifier.widthIn(max = 680.dp).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                        Header(conversation)
                        conversation.buyer?.takeIf { conversation.role == ConversationRole.Seller }?.let { BuyerCard(it, state.backgroundChecks) }
                        if (conversation.messages.isEmpty()) {
                            Text("No messages yet.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }
        // Over the list, and not in it: the list opens at its other end.
        Column(Modifier.align(Alignment.BottomCenter).padding(12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Notice(state.notice)
            Notice(loaded?.refreshError?.let { "This may be out of date. $it" })
            if (isNew) {
                Button(
                    {
                        isNew = false
                        scope.launch { list.animateScrollToItem(0) }
                    },
                    Modifier.heightIn(min = 48.dp).semantics {
                        liveRegion = LiveRegionMode.Polite
                        contentDescription = "New message from ${conversation.other.displayName}"
                    },
                ) {
                    Icon(Icons.Rounded.ArrowDownward, null, Modifier.size(18.dp))
                    Text("New message", Modifier.padding(start = 8.dp))
                }
            }
        }
    }
}

@Composable
private fun Notice(text: String?) {
    if (text != null) {
        Badge(text, Tone.Ink, Modifier.padding(bottom = 8.dp).semantics { liveRegion = LiveRegionMode.Polite })
    }
}

@Composable
private fun Header(conversation: Conversation) {
    val core = LocalCore.current
    val navigator = LocalNavigator.current
    Row(
        Modifier.fillMaxWidth().clickable(onClickLabel = "Open the listing") { navigator.go(ListingRoute(conversation.listingId)) }
            .heightIn(min = 48.dp).padding(vertical = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Avatar(conversation.other.displayName, core.imageUrl(conversation.other.avatarUrl))
        Column(Modifier.weight(1f)) {
            Text("About ${conversation.listingName}", color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Bold)
            val side = when (conversation.role) {
                ConversationRole.Seller -> "You are the seller"
                ConversationRole.Buyer -> "You are the buyer"
                ConversationRole.Unknown -> null
            }
            if (side != null) Text(side, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null)
    }
}

/** What a seller sees about the buyer, as on the website. */
@Composable
private fun BuyerCard(buyer: BuyerSummary, backgroundChecks: Boolean) {
    val core = LocalCore.current
    val text = remember(buyer, backgroundChecks) { BuyerCardText.of(buyer, backgroundChecks) }
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    PeCard(Modifier.semantics(mergeDescendants = true) {}) {
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Avatar(buyer.displayName, core.imageUrl(buyer.avatarUrl), 48.dp)
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), itemVerticalAlignment = Alignment.CenterVertically) {
                    Text(buyer.displayName, style = MaterialTheme.typography.titleMedium)
                    if (buyer.identityVerified) {
                        // The line below says it.
                        Icon(Icons.Rounded.Verified, null, Modifier.size(20.dp), tint = MaterialTheme.colorScheme.primary)
                    }
                    if (buyer.proBuyer) Badge("Pro buyer", Tone.Brand)
                }
                Text(text.summary, style = MaterialTheme.typography.bodyMedium, color = muted)
                Text(text.rating, style = MaterialTheme.typography.bodyMedium, color = muted)
                text.checks.forEach { check ->
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Icon(
                            if (check.met) Icons.Rounded.Check else Icons.Rounded.Remove, null, Modifier.size(18.dp),
                            tint = if (check.met) MaterialTheme.colorScheme.primary else muted,
                        )
                        Text(check.text, style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
        }
    }
}

/** Shows a fetched attachment in the phone's viewer, or asks where to save it. */
@Composable
private fun FileOpening(vm: ThreadViewModel, state: ThreadState) {
    val context = LocalContext.current
    val files = LocalCore.current.files
    val app = context.applicationContext
    /** Kept in case the system's file screen pushes the app out of memory. */
    var saving by rememberSaveable { mutableStateOf<String?>(null) }
    val save = rememberLauncherForActivityResult(CreateDocument("*/*")) { uri ->
        val file = saving?.let(::File)
        saving = null
        vm.viewModelScope.launch {
            val written = uri == null || (file != null && file.exists() && writeTo(app, uri, file.readBytes()))
            file?.delete()
            if (!written) vm.fileFailed("It wasn't saved. Try again.")
        }
    }
    LaunchedEffect(state.ready) {
        val (attachment, file) = state.ready ?: return@LaunchedEffect
        vm.fileTaken()
        // With no app to show it, the person can still keep it.
        if (attachment.opensInViewer && files.view(context, file, attachment.contentType.substringBefore(';').trim())) return@LaunchedEffect
        saving = file.path
        try {
            save.launch(file.name)
        } catch (_: ActivityNotFoundException) {
            vm.fileFailed("No app on this phone can open or save that.")
        }
    }
    state.fileProblem?.let { problem ->
        AlertDialog(
            onDismissRequest = { vm.fileFailed(null) },
            title = { Text("Couldn't open the file") },
            text = { Text(problem) },
            confirmButton = { TextButton({ vm.fileFailed(null) }) { Text("OK") } },
        )
    }
}
