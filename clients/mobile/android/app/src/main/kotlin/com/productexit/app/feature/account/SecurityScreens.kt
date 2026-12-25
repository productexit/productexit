package com.productexit.app.feature.account

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Archive
import androidx.compose.material.icons.rounded.CalendarMonth
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Devices
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.productexit.app.feature.auth.EmailField
import com.productexit.app.feature.auth.FormField
import com.productexit.app.feature.auth.GoToProblem
import com.productexit.app.feature.auth.Intro
import com.productexit.app.feature.auth.LinkButton
import com.productexit.app.feature.auth.Muted
import com.productexit.app.feature.auth.Notice
import com.productexit.app.feature.auth.PasswordField
import com.productexit.app.feature.auth.Success
import com.productexit.app.feature.auth.rememberAnchors
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.ui.ForgotPasswordRoute
import com.productexit.app.ui.LocalNavigator

/** Gives the account another email address. The server then sends that one a link to confirm it. */
@Composable
internal fun ChangeEmailScreen(module: AccountModule) = Personal("Email", "Sign in to change your email.") { user, account ->
    val navigator = LocalNavigator.current
    val viewModel = viewModel(key = "email-${user.id}") { EmailChangeViewModel(account, user, createSavedStateHandle()) }
    val state = viewModel.state
    val problems = state.problems
    val anchors = rememberAnchors(EmailChangeField.entries)
    LaunchedEffect(viewModel) { viewModel.load() }
    GoToProblem(state.attempt, state.firstProblem, anchors)
    LaunchedEffect(state.done) {
        if (!state.done) return@LaunchedEffect
        navigator.back()
        val confirmation = module.auth.notices.confirmation
        confirmation.emailSent()
        if (confirmation.isNeeded) confirmation.open()
    }

    GuardedPage("Email", hasChanges = state.hasEntries && !state.done, busy = state.busy) { modifier ->
        FormColumn(modifier) {
            Intro("Change your email", "We'll send a link to the new address, and tell the old one.")
            Muted("Now: ${user.email}")
            EmailField(
                state.email, viewModel::setEmail, "New email", problems[EmailChangeField.Email], anchor = anchors[EmailChangeField.Email],
            )
            if (state.needsName) {
                Muted(
                    "Your account doesn't have your name yet, and can't be saved without it. " +
                        "Other people will see it in place of your display name.",
                )
                val keyboard = KeyboardOptions(KeyboardCapitalization.Words, autoCorrectEnabled = false, imeAction = ImeAction.Next)
                FormField(
                    "First name", state.firstName, viewModel::setFirstName, problem = problems[EmailChangeField.FirstName],
                    anchor = anchors[EmailChangeField.FirstName], autofill = ContentType.PersonFirstName, keyboard = keyboard,
                )
                FormField(
                    "Last name", state.lastName, viewModel::setLastName, problem = problems[EmailChangeField.LastName],
                    anchor = anchors[EmailChangeField.LastName], autofill = ContentType.PersonLastName, keyboard = keyboard,
                )
            }
            PasswordField(
                "Password", state.password, viewModel::setPassword, problems[EmailChangeField.Password],
                anchor = anchors[EmailChangeField.Password], onDone = viewModel::submit,
            )
            Muted("Until you confirm the new address, you can't make offers, bid, message sellers or sign NDAs.")
            Notice(state.notice)
            PeButton("Change email", viewModel::submit, busy = state.busy)
        }
    }
}

@Composable
internal fun ChangePasswordScreen() = Personal("Password", "Sign in to change your password.") { user, account ->
    val navigator = LocalNavigator.current
    val viewModel = viewModel(key = "password-${user.id}") { PasswordChangeViewModel(account) }
    val state = viewModel.state
    val anchors = rememberAnchors(PasswordField.entries)
    GoToProblem(state.attempt, state.firstProblem, anchors)

    GuardedPage("Password", hasChanges = state.hasEntries, busy = state.busy) { modifier ->
        FormColumn(modifier) {
            Intro("Change your password", "You stay signed in here. Every other device is signed out.")
            PasswordField(
                "Current password", state.current, viewModel::setCurrent, state.problems[PasswordField.Current],
                anchor = anchors[PasswordField.Current], action = ImeAction.Next,
            )
            Column {
                LinkButton("Forgot password?", { navigator.go(ForgotPasswordRoute) }, enabled = !state.busy)
                Muted("Resetting it signs you out here and turns off two-factor.")
            }
            PasswordField(
                "New password", state.new, viewModel::setNew, state.problems[PasswordField.New], "At least 12 characters.",
                anchors[PasswordField.New], isNew = true, action = ImeAction.Next,
            )
            PasswordField(
                "New password again", state.repeated, viewModel::setRepeated, state.problems[PasswordField.Repeated],
                anchor = anchors[PasswordField.Repeated], isNew = true, onDone = viewModel::submit,
            )
            Notice(state.notice)
            Success("Password changed. We've emailed you about it.".takeIf { state.saved })
            PeButton("Change password", viewModel::submit, busy = state.busy)
        }
    }
}

/**
 * Deletes the account, all of it in the app. When it works, the session ends and the account page says until when they
 * can change their mind.
 */
@Composable
internal fun DeleteAccountScreen(module: AccountModule) = Personal("Delete account", "Sign in to delete your account.") { user, account ->
    val navigator = LocalNavigator.current
    val viewModel = viewModel(key = "delete-${user.id}") {
        DeleteAccountViewModel(account, module.core.session, module.auth.farewell, module.scope)
    }
    val state = viewModel.state
    val anchors = rememberAnchors(DeleteField.entries)
    GoToProblem(state.attempt, state.firstProblem, anchors)

    GuardedPage("Delete account", busy = state.busy) { modifier ->
        FormColumn(modifier) {
            Intro("Delete your account")
            PeCard {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Point(Icons.Rounded.CalendarMonth, "We wait 14 days before deleting. Sign in during that time and your account stays.")
                    Point(Icons.Rounded.Devices, "You're signed out on every device now, and we email you the date.")
                    Point(Icons.Rounded.Delete, "After 14 days your details are removed, and that can't be undone.")
                    Point(
                        Icons.Rounded.Archive,
                        "Deals, signed agreements and payment records are kept for seven years, as the law requires, " +
                            "with your personal details removed where the law allows.",
                    )
                }
            }
            state.blockers?.let { Blocked(it) }
            PasswordField(
                "Password", state.password, viewModel::setPassword, state.problems[DeleteField.Password],
                anchor = anchors[DeleteField.Password], action = ImeAction.Next,
            )
            Column {
                LinkButton("Forgot password?", { navigator.go(ForgotPasswordRoute) }, enabled = !state.busy)
                Muted(
                    "Resetting it signs you out here and turns off two-factor. " +
                        "Sign in with the new one, then come back here to delete your account.",
                )
            }
            FormField(
                "Type ${DeleteAccountViewModel.WORD} to confirm", state.confirmation, viewModel::setConfirmation,
                problem = state.problems[DeleteField.Confirmation], anchor = anchors[DeleteField.Confirmation],
                keyboard = KeyboardOptions(KeyboardCapitalization.Characters, autoCorrectEnabled = false, imeAction = ImeAction.Done),
            )
            Notice(state.notice)
            PeButton("Delete my account", viewModel::submit, kind = ButtonKind.Danger, busy = state.busy)
        }
    }
}

@Composable
private fun Point(icon: ImageVector, text: String) = Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
    Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
    Text(text, Modifier.weight(1f))
}

/** The server's words, and what to do about them. */
@Composable
private fun Blocked(blockers: String) {
    val navigator = LocalNavigator.current
    PeCard(Modifier.semantics { liveRegion = LiveRegionMode.Polite }) {
        SectionTitle("Something to finish first", Modifier.semantics { heading() })
        Text(blockers, Modifier.padding(vertical = 12.dp))
        Muted(
            "Your account hasn't changed. Do this on the website, then come back here and delete your account. " +
                "If you're stuck, email $SUPPORT_EMAIL.",
        )
        LinkButton("Open the website", { navigator.openWebsite("/") })
    }
}
