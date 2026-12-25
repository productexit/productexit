package com.productexit.app.feature.listing

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.core.net.UploadFile
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.ui.InboxRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.ThreadRoute
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

@Composable
fun ReportScreen(viewModel: ReportViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    FormPage("Report this listing", state.hasEntries, state.working, "Discard this report?", "Keep writing") { modifier ->
        SignedInOnly("Sign in to report a listing.", modifier) {
            if (state.sent) return@SignedInOnly DonePage("Thanks. Our team will take a look.", modifier)
            FormColumn(modifier) {
                Choice("What's wrong?", ReportReason.entries.map { it to it.label }, state.reason, viewModel::setReason)
                Field(
                    "Details (optional)", state.detail, viewModel::setDetail, hint = "Up to 2,000 characters.", problem = state.problem,
                    lines = 4, enabled = !state.working,
                )
                NoticeText(state.notice)
                PeButton("Send report", viewModel::submit, busy = state.working)
            }
        }
    }
}

@Composable
fun AskSellerScreen(viewModel: AskSellerViewModel, listing: String, seller: String) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val context = LocalContext.current
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        val app = context.applicationContext // reading goes on when the screen turns
        if (uris.isNotEmpty()) viewModel.add(uris.size) { index, wanted -> readPicked(app, uris[index], wanted) }
    }
    val conversation = state.conversationId
    LaunchedEffect(conversation, state.unconfirmed) {
        if (conversation != null && !state.unconfirmed) {
            viewModel.conversationShown()
            navigator.back() // the conversation takes the form's place
            navigator.go(ThreadRoute(conversation))
        }
    }
    FormPage("Ask about $listing", state.hasDraft, state.sending, "Discard this message?") { modifier ->
        SignedInOnly("Sign in to message the seller.", modifier) {
            FormColumn(modifier) {
                Text("Your message goes to $seller. You'll be told when they reply, and the conversation is in your Inbox.")
                Field(
                    "Your question", state.text, viewModel::setText, placeholder = "What would you like to know?", lines = 5,
                    hint = state.remaining?.let { "$it characters left" }, problem = state.textProblem, enabled = !state.sending,
                )
                state.files.forEach { file ->
                    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween, Alignment.CenterVertically) {
                        Text("${file.name} · ${sizeText(file.bytes.size.toLong())}", Modifier.weight(1f))
                        IconButton({ viewModel.remove(file) }, enabled = !state.sending) { Icon(Icons.Rounded.Close, "Remove ${file.name}") }
                    }
                }
                Problem(state.fileProblem)
                PeButton("Attach files", { picker.launch(arrayOf("*/*")) }, kind = ButtonKind.Outline, enabled = !state.sending)
                NoticeText(state.problem)
                if (state.unconfirmed) {
                    PeButton(
                        if (conversation != null) "Open the conversation" else "Open your Inbox",
                        { if (conversation != null) navigator.go(ThreadRoute(conversation)) else navigator.tab(InboxRoute()) },
                    )
                }
                PeButton(
                    if (state.unconfirmed) "Send it again" else "Send message", viewModel::send, busy = state.sending, enabled = state.canSend || state.sending,
                    kind = if (state.unconfirmed) ButtonKind.Outline else ButtonKind.Primary,
                )
            }
        }
    }
}

/** Reads a chosen file, up to the limit. @param wanted false when there is no room for it, so only its name is needed */
private suspend fun readPicked(context: Context, uri: Uri, wanted: Boolean): PickedFile = withContext(Dispatchers.IO) {
    var name = uri.lastPathSegment?.substringAfterLast('/') ?: "file"
    var size: Long? = null
    try {
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { row ->
            if (row.moveToFirst()) {
                row.getString(0)?.let { name = it }
                if (!row.isNull(1)) size = row.getLong(1)
            }
        }
        if (!wanted) return@withContext PickedFile.Refused(name, PickedFile.Refusal.OverLimit)
        if ((size ?: 0) > PickedFile.MAX_BYTES) return@withContext PickedFile.Refused(name, PickedFile.Refusal.TooLarge)
        val bytes = context.contentResolver.openInputStream(uri)?.use { it.readNBytesCompat(PickedFile.MAX_BYTES + 1) }
        when {
            bytes == null -> PickedFile.Refused(name, PickedFile.Refusal.Unreadable)
            bytes.isEmpty() -> PickedFile.Refused(name, PickedFile.Refusal.Empty)
            bytes.size > PickedFile.MAX_BYTES -> PickedFile.Refused(name, PickedFile.Refusal.TooLarge)
            else -> PickedFile.Read(UploadFile(name, context.contentResolver.getType(uri) ?: "application/octet-stream", bytes))
        }
    } catch (_: IOException) {
        PickedFile.Refused(name, PickedFile.Refusal.Unreadable)
    } catch (_: RuntimeException) {
        // Another app's provider can throw what it likes, such as SecurityException.
        PickedFile.Refused(name, PickedFile.Refusal.Unreadable)
    }
}
