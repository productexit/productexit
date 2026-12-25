package com.productexit.app.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.productexit.app.core.session.SessionState
import com.productexit.app.feature.account.ChangeEmailRoute
import com.productexit.app.feature.account.LegalPage
import com.productexit.app.feature.account.formatDay
import com.productexit.app.feature.account.legalKind
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.FullScreenDialog
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.NavRow
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.TitledScreen
import com.productexit.app.ui.LocalNavigator
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.launch

/** Over every screen: confirm your email, agree to updated terms. */
@Composable
fun AuthNotices(module: AuthModule) {
    val navigator = LocalNavigator.current
    val notices = module.notices
    val current by notices.current.collectAsStateWithLifecycle(null)

    LaunchedEffect(module, navigator) {
        module.prompt.ask.filterNotNull().collect { if (module.prompt.takeOpening(it)) navigator.signIn() }
    }
    LifecycleStartEffect(module) {
        module.scope.launch { notices.becameActive() }
        onStopOrDispose {}
    }

    // A dialog, because what the server refused often comes from a sheet, which is over the screen itself.
    when (current) {
        AccountNotices.Notice.UpdatedTerms -> FullScreenDialog({}) { UpdatedTermsNotice(module) }
        AccountNotices.Notice.ConfirmEmail -> FullScreenDialog(notices::dismiss) { ConfirmEmailNotice(module) }
        null -> Unit
    }
}

@Composable
private fun UpdatedTermsNotice(module: AuthModule) {
    val terms = module.notices.terms
    val state by terms.state.collectAsStateWithLifecycle()
    var reading by rememberSaveable { mutableStateOf<String?>(null) }
    // The version they are asked to agree to, even if a newer one starts meanwhile.
    val document = state.documents.firstOrNull { it.id == reading }
    val kind = document?.let { legalKind(it.kind) }
    if (document != null && kind != null) {
        BackHandler { reading = null }
        return LegalPage(kind, document.version, onBack = { reading = null }, isInDialog = true)
    }

    TitledScreen("Updated terms") { modifier ->
        FormColumn(modifier) {
            Intro(
                "We've updated our terms",
                "Review and accept the updated documents to keep making offers, bidding and messaging.",
            )
            state.documents.forEach {
                PeCard {
                    NavRow(
                        "${it.title} (version ${it.version})", { reading = it.id },
                        detail = "In force since ${formatDay(it.effectiveAt)}",
                    )
                }
            }
            Notice(state.notice)
            if (state.documents.isEmpty()) {
                PeButton("Try again", { module.scope.launch { terms.load() } }, busy = state.busy)
            } else {
                PeButton("I agree", { module.scope.launch { terms.accept() } }, busy = state.busy)
            }
            // Never disabled: a slow request must not keep them here.
            PeButton("Sign out", { module.scope.launch { module.core.session.signOut() } }, kind = ButtonKind.Outline)
        }
    }
}

@Composable
private fun ConfirmEmailNotice(module: AuthModule) {
    val confirmation = module.notices.confirmation
    val state by confirmation.state.collectAsStateWithLifecycle()
    val session by module.core.session.state.collectAsStateWithLifecycle()
    val email = (session as? SessionState.SignedIn)?.user?.email.orEmpty()
    val lifecycle = LocalLifecycleOwner.current
    LaunchedEffect(confirmation) { lifecycle.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { confirmation.watch() } }

    TitledScreen(
        "Confirm your email",
        navigationIcon = { IconButton(confirmation::close) { Icon(Icons.Rounded.Close, "Close") } },
    ) { modifier ->
        FormColumn(modifier) {
            when (val step = state.step) {
                ConfirmStep.Waiting -> Waiting(module, state, email, null)
                is ConfirmStep.Expired -> Waiting(module, state, email, step.message)
                ConfirmStep.Confirming -> {
                    Intro("Confirm your email", "Confirming $email")
                    Loading(Modifier.fillMaxWidth())
                }
                is ConfirmStep.Confirmed -> {
                    Column(Modifier.semantics { liveRegion = LiveRegionMode.Polite }) { Intro("Your email is confirmed", step.email) }
                    Muted(
                        if (state.wasRefused) {
                            "Go back and try again: you can now make offers, bid, message sellers and sign NDAs."
                        } else {
                            "You can now make offers, bid, message sellers and sign NDAs."
                        },
                    )
                    PeButton("Done", confirmation::close)
                }
                is ConfirmStep.WrongAccount -> {
                    Intro("This link is for another account", "You're signed in as $email.")
                    Notice(step.message)
                    Muted("The link hasn't been used, so it will work once you switch.")
                    PeButton("Switch account", { module.scope.launch { confirmation.switchAccount() } })
                    PeButton("Stay in this account", confirmation::close, kind = ButtonKind.Outline)
                }
                is ConfirmStep.Failed -> {
                    Intro("Couldn't confirm your email", "The link still works.")
                    Notice(step.message)
                    PeButton("Try again", { module.scope.launch { confirmation.confirm() } })
                }
            }
        }
    }
}

@Composable
private fun Waiting(module: AuthModule, state: ConfirmEmailState, email: String, problem: String?) {
    val confirmation = module.notices.confirmation
    val navigator = LocalNavigator.current
    Intro("Confirm your email", "You need this to make offers, bid, message sellers, sign NDAs or list a business.")
    Notice(problem)
    PeCard {
        Muted(if (problem == null) "Open the link we sent to" else "Get a new link, sent to")
        Text(email, Modifier.padding(vertical = 8.dp), style = MaterialTheme.typography.titleMedium)
        Muted(
            "You can tap the link on this phone, or open it on any device where you're signed in. " +
                "It works for 48 hours, and this page notices once you've used it.",
        )
    }
    Muted("No email? Look in your spam folder, or send it again. You can ask once a minute, and five times a day.")
    Notice(state.sendProblem)
    if (state.sendProblem == null) Success(state.sendResult)
    PeButton("Send the email again", confirmation::resend, busy = state.sending)
    Column {
        LinkButton("Wrong address? Change it", {
            confirmation.close()
            navigator.go(ChangeEmailRoute)
        })
        LinkButton("Sign out", { module.scope.launch { module.core.session.signOut() } })
    }
}

/** Above the tabs' bar until the email address is confirmed. */
@Composable
fun ConfirmEmailBanner(module: AuthModule) {
    val confirmation = module.notices.confirmation
    val session by module.core.session.state.collectAsStateWithLifecycle()
    val state by confirmation.state.collectAsStateWithLifecycle()
    val user = (session as? SessionState.SignedIn)?.user ?: return
    if (user.emailVerified) return
    Surface(color = MaterialTheme.colorScheme.primaryContainer, contentColor = MaterialTheme.colorScheme.onPrimaryContainer) {
        Column(Modifier.fillMaxWidth().padding(start = 16.dp, end = 8.dp, top = 10.dp)) {
            Text("Confirm your email", style = MaterialTheme.typography.titleSmall)
            Text(
                state.sendResult ?: "We sent a link to ${user.email}.",
                Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                style = MaterialTheme.typography.bodyMedium,
            )
            // Wraps, so there is room for large text.
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(confirmation::open, Modifier.heightIn(min = 48.dp)) { Text("How to confirm it") }
                TextButton(
                    confirmation::resend,
                    Modifier.heightIn(min = 48.dp).semantics { contentDescription = "Resend the confirmation email" },
                    enabled = !state.sending,
                ) { Text(if (state.sending) "Sending…" else "Resend") }
            }
        }
    }
}
