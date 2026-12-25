package com.productexit.app.feature.auth

import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard

/** Asks for a reset link. The link opens the website, where the new password is chosen. */
@Composable
internal fun ForgotPasswordPage(
    viewModel: PasswordResetViewModel,
    email: String,
    onEmail: (String) -> Unit,
    doneLabel: String,
    onDone: () -> Unit,
    modifier: Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val anchor = remember { FieldAnchor() }
    LaunchedEffect(state.attempt) { if (state.problem != null) anchor.show() }

    FormColumn(modifier) {
        val address = state.sentTo
        if (address != null) {
            Intro("Check your email")
            PeCard(Modifier.semantics { liveRegion = LiveRegionMode.Polite }) {
                Text("Open the link we sent", style = MaterialTheme.typography.titleMedium)
                Muted(
                    "If an account exists for $address, we've sent a link to reset the password. " +
                        "It expires in an hour. If it isn't there in a few minutes, look in your spam folder.",
                    Modifier.padding(top = 8.dp),
                )
            }
            PeButton(doneLabel, onDone)
            LinkButton("Use another email", viewModel::startAgain)
        } else {
            Intro("Reset your password", "Enter your email and we'll send you a link to choose a new password.")
            EmailField(
                email,
                {
                    onEmail(it)
                    viewModel.edited()
                },
                problem = state.problem, anchor = anchor, action = ImeAction.Send, onDone = { viewModel.send(email) },
            )
            Notice(state.notice)
            PeButton("Send reset link", { viewModel.send(email) }, busy = state.busy)
        }
    }
}
