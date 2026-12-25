package com.productexit.app.feature.listing

import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.activity.compose.LocalActivity
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.Badge
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.NavRow
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.common.rememberNow
import com.productexit.app.feature.offers.DateWords
import com.productexit.app.ui.LocalNavigator

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DataRoomScreen(viewModel: DataRoomViewModel, listing: String) {
    val page by viewModel.page.collectAsStateWithLifecycle()
    val state by viewModel.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val core = LocalCore.current
    val context = LocalContext.current
    var discarding by remember { mutableStateOf(false) }
    ShowFile(state.ready, { core.files.view(context, it.file, it.contentType) }) { if (it) viewModel.shown() else viewModel.cannotShow() }

    val viewing = state.viewing
    val leave = {
        when {
            viewing != null -> viewModel.closeViewer()
            state.sending -> Unit
            state.asking && state.question.isNotBlank() -> discarding = true
            state.asking -> viewModel.discardQuestion()
            else -> navigator.back()
        }
    }
    BackHandler(enabled = viewing != null || state.asking || state.sending, onBack = leave)
    SubPage(viewing?.name ?: if (state.asking) "Ask the seller" else "Data room", onBack = leave) { modifier ->
        SignedInOnly("Sign in to open the data room.", modifier) {
            LoadableContent(page, viewModel::refresh, modifier, errorTitle = "Couldn't load the data room") { room ->
                when {
                    viewing != null -> ViewOnlyFile(viewing, modifier)
                    state.asking && room.canAsk -> QuestionForm(viewModel, state, room, modifier)
                    else -> PullToRefreshBox((page as? Loadable.Loaded)?.refreshing == true, { viewModel.refresh(pulled = true) }, modifier) {
                        Room(viewModel, state, room, listing, (page as? Loadable.Loaded)?.refreshError)
                    }
                }
            }
        }
    }
    if (discarding) {
        ConfirmDialog(
            "Discard this question?", "What you entered won't be kept.", "Discard",
            onConfirm = {
                discarding = false
                viewModel.discardQuestion()
            },
            onDismiss = { discarding = false }, danger = true, dismiss = "Keep writing",
        )
    }
}

@Composable
private fun ViewOnlyFile(viewing: DataRoomState.Viewing, modifier: Modifier) {
    // Nor in screenshots or the recent apps.
    val window = LocalActivity.current?.window
    DisposableEffect(window) {
        window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        onDispose { window?.clearFlags(WindowManager.LayoutParams.FLAG_SECURE) }
    }
    Column(modifier) {
        Banner(DataRoomViewModel.VIEW_ONLY_TEXT)
        FileContent(viewing.file, viewing.name, Modifier.fillMaxWidth().weight(1f))
    }
}

@Composable
private fun Room(viewModel: DataRoomViewModel, state: DataRoomState, room: DataRoom, listing: String, refreshError: String?) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val now = rememberNow()
    val dates = remember { DateWords() }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(pagePadding), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        item {
            Gap {
                Text(listing, style = MaterialTheme.typography.titleLarge)
                Text("Files the seller has shared for this sale.", color = muted)
                ErrorText(refreshError?.let { "Couldn't refresh. $it" })
                NoticeText(state.notice)
                state.done?.let { Banner(it, Modifier.announced(), Tone.Good) }
            }
        }
        if (room.folders.isEmpty()) item { Text("Nothing has been shared yet.") }
        items(room.folders, { it.id }) { folder -> Folder(folder, state.opening) { viewModel.open(it.id, it.name, it.mime) } }
        item {
            Gap {
                SectionTitle("Questions")
                if (room.questions.isEmpty()) {
                    Text(if (room.canAsk) "No questions yet. Ask the seller about anything in the room." else "No questions yet.", color = muted)
                }
                if (room.canAsk) PeButton("Ask the seller a question", viewModel::startAsking, kind = ButtonKind.Outline)
            }
        }
        items(room.questions, { "question ${it.id}" }) { question ->
            PeCard {
                Gap {
                    if (question.status.label.isNotEmpty()) {
                        Badge(question.status.label, if (question.status == QuestionStatus.Answered) Tone.Good else Tone.Neutral)
                    }
                    Text(question.question, style = MaterialTheme.typography.titleMedium)
                    Text(
                        listOf(question.folderName.ifEmpty { "The whole room" }, dates.activity(question.createdAt, now)).joinToString(" · "),
                        style = MaterialTheme.typography.bodySmall, color = muted,
                    )
                    if (question.answer.isNotEmpty()) Text(question.answer)
                    question.files.forEach { file ->
                        NavRow(file.name, { viewModel.open(file.id, file.name, file.mime) }, detail = "Opening…".takeIf { state.opening == file.id })
                    }
                    if (room.canAsk && question.status != QuestionStatus.Closed) {
                        PeButton("Close question", { viewModel.close(question.id) }, kind = ButtonKind.Outline, busy = state.closing == question.id)
                    }
                }
            }
        }
    }
}

@Composable
private fun Folder(folder: DataRoom.Folder, opening: String?, onOpen: (DataRoom.File) -> Unit) = PeCard {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val dates = remember { DateWords() }
    Gap {
        SectionTitle(folder.name)
        folder.access.label?.let { Badge(it) }
        if (folder.viewOnly) Text(DataRoomViewModel.VIEW_ONLY_TEXT, style = MaterialTheme.typography.bodySmall, color = muted)
        if (folder.files.isEmpty()) Text("This folder is empty.", color = muted)
        folder.files.forEachIndexed { index, file ->
            if (index > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            NavRow(
                file.name, { onOpen(file) },
                detail = if (opening == file.id) "Opening…"
                else listOfNotNull("New".takeIf { file.new }, sizeText(file.size), dates.medium(file.createdAt)).joinToString(" · "),
            )
        }
    }
}

@Composable
private fun QuestionForm(viewModel: DataRoomViewModel, state: DataRoomState, room: DataRoom, modifier: Modifier) = FormColumn(modifier) {
    Field(
        "Your question", state.question, viewModel::setQuestion,
        hint = "${DataRoomViewModel.count(state.question)} characters. Only you and the seller see it.",
        problem = state.questionProblem, lines = 4, enabled = !state.sending,
    )
    if (room.folders.isNotEmpty()) {
        Choice("About", listOf<Pair<String?, String>>(null to "The whole room") + room.folders.map { it.id to it.name }, state.folderId, viewModel::setFolder)
    }
    NoticeText(state.notice)
    PeButton("Send question", viewModel::ask, busy = state.sending)
}
