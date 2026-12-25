package com.productexit.app.feature.account

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.feature.auth.Intro
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.common.Browser
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SubPage
import com.productexit.app.model.KycStatus

/** Stripe checks an ID and a selfie, on its own page. The app learns only how it went. */
@Composable
internal fun IdentityScreen() = Personal("Identity", "Sign in to verify your identity.") { user, account ->
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val check = viewModel(key = "identity-${user.id}") { IdentityViewModel(account, createSavedStateHandle()) }
    val status = user.kycStatus
    LifecycleResumeEffect(check) {
        check.resumed()
        onPauseOrDispose {}
    }
    LaunchedEffect(check, status) { lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { check.watch() } }
    LaunchedEffect(check.page) {
        check.page?.let {
            check.opened()
            Browser(context).openTab(it)
        }
    }

    SubPage("Identity") { modifier ->
        FormColumn(modifier) {
            Intro("Verify your identity", "An identity badge then shows next to your name, so people know you are who you say.")
            PeCard(Modifier.fillMaxWidth().semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }) {
                val (title, text) = when (status) {
                    KycStatus.Unverified -> "Not verified yet" to null
                    KycStatus.Pending -> "Stripe is checking your ID" to
                        "This usually takes a few minutes, and this page updates when it's done."
                    KycStatus.Verified -> "Your identity is verified" to null
                    KycStatus.Rejected -> "Not verified" to user.identityError.ifEmpty { "Stripe couldn't verify your identity." }
                    KycStatus.Unknown -> "Unknown" to
                        "This version of the app doesn't know how your check stands. Update the app, or look on the website."
                }
                Text(title, style = MaterialTheme.typography.titleMedium)
                if (text != null) Muted(text, Modifier.padding(top = 4.dp))
            }
            Notice(check.notice)
            if (status.canStart) {
                Muted(
                    "You take a picture of a government ID and a selfie on Stripe's page. " +
                        "Stripe tells us only whether they match. We never see or store your ID.",
                )
                PeButton(if (status == KycStatus.Rejected) "Try again" else "Verify with Stripe", check::start, busy = check.busy)
                Muted("When Stripe says you're finished, close its page to come back here.")
            } else if (status == KycStatus.Pending) {
                PeButton("Check now", check::refresh, kind = ButtonKind.Outline, busy = check.busy)
            }
        }
    }
}
