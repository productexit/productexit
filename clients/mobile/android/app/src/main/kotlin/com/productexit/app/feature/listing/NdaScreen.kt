package com.productexit.app.feature.listing

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone

@Composable
fun NdaScreen(viewModel: NdaViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    FormPage(
        "Non-disclosure agreement", state.hasEntries, state.status.isWorking, discard = "Leave without signing?", keep = "Keep reading",
    ) { modifier ->
        SignedInOnly("Sign in to read and sign the NDA.", modifier) {
            if (state.status == SendStatus.Sent) {
                DonePage("NDA signed. The seller is reviewing your request.", modifier)
            } else {
                LoadableContent(state.agreement, viewModel::retry, modifier, errorTitle = "Couldn't load the NDA") { NdaForm(viewModel, state, it, modifier) }
            }
        }
    }
}

@Composable
private fun NdaForm(viewModel: NdaViewModel, state: NdaState, nda: NdaAgreement, modifier: Modifier) = FormColumn(modifier) {
    if (state.documentChanged) {
        Banner("This document changed since you opened it. Review it again before you sign.", Modifier.announced(), Tone.Amber)
    }
    when (val pdf = state.pdf) {
        NdaPdf.NotNeeded -> TextBox(nda.text)
        NdaPdf.Loading -> Loading(Modifier.fillMaxWidth())
        is NdaPdf.Failed -> InlineError("Couldn't load the NDA, so it can't be signed yet. ${pdf.message}", viewModel::retryPdf)
        is NdaPdf.Ready -> PdfDocument(nda.documentName.ifEmpty { "NDA.pdf" }, pdf, viewModel::pdfOpened)
    }
    CheckRow(
        "I've read this NDA and agree to its terms. Typing my name is my signature.", state.agreesToTerms, viewModel::agreeToTerms,
        enabled = state.isShown,
    )
    when (val consent = state.consent) {
        Loadable.Loading -> Loading(Modifier.fillMaxWidth())
        is Loadable.Failed -> InlineError(
            "Couldn't load the electronic signature consent, so you can't sign yet. ${consent.message}", viewModel::retryConsent,
        )
        is Loadable.Loaded -> {
            SectionTitle("Consent to electronic records and signatures")
            TextBox(consent.value.text)
            CheckRow(
                "I have read the consent to electronic records and signatures above, and I agree to sign electronically.",
                state.agreesToConsent, viewModel::agreeToConsent,
            )
        }
    }
    Field("Type your full name to sign", state.name, viewModel::setName, problem = state.nameProblem)
    Text(
        "We'll email you a copy. ${nda.sellerName} then reviews your profile and decides whether to share the confidential details.",
        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    NoticeText(state.notice)
    RequirementsNotice(state.requirements)
    SendButton("Sign NDA", state.status, viewModel::sign, viewModel::checkAgain)
}

/** A legal text in a box that scrolls by itself, so that the form below stays near. */
@Composable
private fun TextBox(text: String) = SelectionContainer(
    Modifier.fillMaxWidth().heightIn(max = 360.dp).border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(12.dp))
        .verticalScroll(rememberScrollState()).padding(16.dp),
) { Text(text, style = MaterialTheme.typography.bodyMedium) }

/** The seller's PDF: in the phone's own viewer, or in the app when there is none. */
@Composable
private fun PdfDocument(name: String, pdf: NdaPdf.Ready, onOpened: () -> Unit) {
    val core = LocalCore.current
    val context = LocalContext.current
    var inApp by remember(pdf.file) { mutableStateOf(false) }
    PeCard {
        Gap {
            Text(name, style = MaterialTheme.typography.titleMedium)
            Text(if (pdf.opened) "Opened. You can open it again at any time." else "Open the NDA and read it before you sign.")
            PeButton("Open PDF", {
                if (!core.files.view(context, pdf.file, "application/pdf")) inApp = true
                onOpened()
            }, kind = if (pdf.opened) ButtonKind.Outline else ButtonKind.Primary)
        }
    }
    if (inApp) {
        Dialog({ inApp = false }, DialogProperties(usePlatformDefaultWidth = false)) {
            SubPage(name, onBack = { inApp = false }) { FileContent(ReadyFile(pdf.file, "application/pdf"), name, it) }
        }
    }
}

@Composable
fun SignedCopiesScreen(viewModel: SignedCopiesViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val core = LocalCore.current
    val context = LocalContext.current
    var noApp by remember { mutableStateOf(false) }
    ShowFile(state.ready, { core.files.view(context, it.file, it.contentType) }) { worked ->
        noApp = !worked
        viewModel.shown()
    }
    SubPage("Your signed copy") { modifier ->
        SignedInOnly("Sign in to see what you signed.", modifier) {
            LoadableContent(state.copies, viewModel::refresh, modifier, errorTitle = "Couldn't load your signed copy") { copies ->
                if (copies.isEmpty()) {
                    return@LoadableContent Message("No signed copy yet", "It shows here a minute after you sign.", modifier.fillMaxSize())
                }
                LazyColumn(modifier, contentPadding = PaddingValues(pagePadding), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                    item { ErrorText(if (noApp) DataRoomViewModel.NO_APP else state.problem) }
                    items(copies, { it.id }) { copy ->
                        PeCard {
                            Gap {
                                Text("Non-disclosure agreement", style = MaterialTheme.typography.titleMedium)
                                Text(copy.detail(), color = MaterialTheme.colorScheme.onSurfaceVariant)
                                if (copy.status == "ready") {
                                    PeButton(
                                        "Open PDF", { viewModel.open(copy) },
                                        Modifier.semantics { contentDescription = "Open your signed copy of the NDA" },
                                        ButtonKind.Outline, busy = state.opening == copy.id,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
