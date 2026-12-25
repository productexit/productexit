package com.productexit.app.feature.account

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts.OpenDocument
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.feature.auth.Intro
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.auth.Success
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.Tone

/** A bank or brokerage statement for an admin to review. Sellers then see the tier, never the amount. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ProofOfFundsScreen() = Personal("Proof of funds", "Sign in to add proof of funds.") { user, account ->
    val context = LocalContext.current.applicationContext
    val form = viewModel(key = "proof-${user.id}") { ProofOfFundsViewModel(account, AndroidPictures) }
    val state = form.state
    LaunchedEffect(form) { form.load() }
    val photos = rememberLauncherForActivityResult(PickVisualMedia()) { uri ->
        if (uri != null) form.choose { readPicked(context, uri, name = "statement") }
    }
    val files = rememberLauncherForActivityResult(OpenDocument()) { uri -> if (uri != null) form.choose { readPicked(context, uri) } }

    GuardedPage("Proof of funds", hasChanges = state.file != null, busy = state.busy) { modifier ->
        PullToRefreshBox(state.refreshing && state.proof != null, form::load, modifier) {
            FormColumn(Modifier.fillMaxSize()) {
                Intro(
                    "Proof of funds",
                    "Upload a bank or brokerage statement. An admin sets a tier from it. Sellers see the tier, never the amount.",
                )
                Standing(state, form::load)
                Muted("A verified tier lasts 90 days, and the statement is deleted 30 days after review.")
                state.file?.let { Chosen(it) }
                if (state.opening) Working("Opening the file")
                Notice(state.notice)
                Success("Statement sent. You'll get an email when it has been reviewed.".takeIf { state.uploaded })
                if (state.file != null) PeButton("Upload statement", form::upload, busy = state.busy)
                val canChoose = !state.busy && !state.opening
                PeButton(
                    "Choose a file", { files.launch(arrayOf("application/pdf", "image/*")) },
                    kind = if (state.file == null && !state.uploaded) ButtonKind.Primary else ButtonKind.Outline, enabled = canChoose,
                )
                PeButton(
                    "Choose from your photos", { photos.launch(PickVisualMediaRequest(PickVisualMedia.ImageOnly)) },
                    kind = ButtonKind.Outline, enabled = canChoose,
                )
                Muted("A PDF or a picture, up to 10 MB. A photo is sent without where it was taken.")
            }
        }
    }
}

@Composable
private fun Standing(state: ProofOfFundsState, onRetry: () -> Unit) {
    val proof = state.proof
    val error = state.loadError
    if (proof != null) {
        val tone = when (proof.status) {
            ProofStatus.Verified -> Tone.Good
            ProofStatus.Rejected, ProofStatus.Expired -> Tone.Bad
            ProofStatus.Pending -> Tone.Amber
            ProofStatus.None, ProofStatus.Unknown -> Tone.Neutral
        }
        Banner(proof.summary(), Modifier.semantics { liveRegion = LiveRegionMode.Polite }, tone)
        if (error != null) Muted("This may be out of date. $error")
    } else if (error != null) {
        InlineError("Couldn't load where it stands. $error", onRetry)
    } else {
        Working("Loading where it stands")
    }
}

@Composable
private fun Chosen(file: StatementFile) = PeCard(Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }) {
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
        val isPdf = file.contentType == "application/pdf"
        Icon(if (isPdf) Icons.Rounded.Description else Icons.Rounded.Image, null, tint = MaterialTheme.colorScheme.primary)
        Column(Modifier.weight(1f)) {
            Text(file.name)
            Muted(file.size)
        }
    }
}
