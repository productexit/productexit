package com.productexit.app.feature.pages

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Flag
import androidx.compose.material.icons.rounded.Star
import androidx.compose.material.icons.rounded.StarBorder
import androidx.compose.material.icons.rounded.Verified
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.toClipEntry
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import androidx.core.net.toUri
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.blocks.BlockMenu
import com.productexit.app.feature.common.Avatar
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.InlineError
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SubPage
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.ProfileRoute
import kotlinx.coroutines.launch

private const val SUPPORT = "support@productexit.com"

/** Who someone is, their track record and reviews, and what they look for as a buyer. */
@Composable
fun ProfileScreen(vm: ProfileViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val context = LocalContext.current
    val page = LocalCore.current.siteUrl + "/u/" + Uri.encode(vm.userId)
    val profile = (state.profile as? Loadable.Loaded)?.value
    val hasDraft = state.answer?.text?.isNotBlank() == true
    var leaving by remember { mutableStateOf(false) }
    var noMailApp by remember { mutableStateOf(false) }
    // Reporting a person goes to support by email: there is no form for it. Blocking is separate.
    val report = { if (!emailSupport(context, page)) noMailApp = true }
    BackHandler(hasDraft) { leaving = true }

    SubPage(
        profile?.name ?: "Profile",
        onBack = { if (hasDraft) leaving = true else navigator.back() },
        actions = {
            if (profile != null && !vm.isMine(state)) {
                if (state.me == null || state.blocked != null) {
                    BlockMenu(
                        vm.blocking, vm.userId, profile.name, state.blocked == true, vm::confirmBlock,
                        reportNeedsAccount = false, report = report,
                    )
                } else {
                    // Block or Unblock waits until it is known which. Reporting doesn't.
                    IconButton(report) { Icon(Icons.Rounded.Flag, "Report ${profile.name}") }
                }
            }
        },
    ) { modifier ->
        RefreshablePage(state.profile, vm::refresh, modifier) { Profile(it, state, vm) }
    }

    if (leaving) {
        ConfirmDialog(
            "Leave without saving?", "What you typed won't be kept.", "Discard changes",
            onConfirm = {
                leaving = false
                vm.closeAnswer()
                navigator.back()
            },
            onDismiss = { leaving = false }, danger = true, dismiss = "Keep editing",
        )
    }
    if (noMailApp) NoMailApp(page) { noMailApp = false }
}

private fun emailSupport(context: Context, page: String): Boolean {
    val query = "subject=" + Uri.encode("Report a profile") +
        "&body=" + Uri.encode("I'd like to report this profile: $page\n\nWhat's wrong:\n")
    return try {
        context.startActivity(Intent(Intent.ACTION_SENDTO, "mailto:$SUPPORT?$query".toUri()))
        true
    } catch (_: ActivityNotFoundException) {
        false
    }
}

@Composable
private fun NoMailApp(page: String, onDismiss: () -> Unit) {
    val clipboard = LocalClipboard.current
    val scope = rememberCoroutineScope()
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Email support") },
        text = { Text("There's no mail app on this phone. Email $SUPPORT the profile's address, $page, and say what's wrong.") },
        confirmButton = {
            TextButton({
                scope.launch {
                    clipboard.setClipEntry(ClipData.newPlainText("Email address", SUPPORT).toClipEntry())
                    onDismiss()
                }
            }) { Text("Copy the address") }
        },
        dismissButton = { TextButton(onDismiss) { Text("OK") } },
    )
}

@Composable
private fun Profile(profile: PublicProfile, state: ProfileState, vm: ProfileViewModel) {
    val core = LocalCore.current
    Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
        Avatar(profile.name, core.imageUrl(profile.avatarUrl), 72.dp)
        PageTitle(profile.name, subtitle = profile.subtitle())
    }
    if (profile.identityVerified) Verified("Identity verified with Stripe Identity.")
    if (profile.backgroundClear) Verified("Background check clear with Checkr.")
    state.blocksError?.let { InlineError(it, vm::retryBlocks) }

    SectionTitle("About me")
    if (profile.about.isEmpty()) Quiet("No bio yet.", large = true) else Text(profile.about)

    Track(profile)
    SectionTitle("Reviews")
    if (state.reviews.isEmpty()) Quiet("No reviews yet. Both sides review each other after a deal completes.", large = true)
    state.reviews.forEach { ReviewCard(it, state, vm) }
    if (state.moreError != null) {
        InlineError(state.moreError, vm::loadMore)
    } else if (state.hasMore) {
        PeButton("Show more reviews", vm::loadMore, busy = state.loadingMore, kind = ButtonKind.Outline)
    }

    profile.buyer?.let { Buyer(it) }
    if (profile.expertise.isNotEmpty()) {
        SectionTitle("My expertise")
        Tags(profile.expertise)
    }
    if (vm.isMine(state)) Quiet("This is how other people see your profile. Change it in Account.")
}

@Composable
private fun Verified(text: String) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
        Icon(Icons.Rounded.Verified, null, tint = MaterialTheme.colorScheme.primary)
        Text(text, style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun Track(profile: PublicProfile) {
    val track = profile.track
    SectionTitle("Track record on Product Exit")
    PeCard {
        Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Fact("Deals as seller", "${track.dealsAsSeller}")
            Fact("Deals as buyer", "${track.dealsAsBuyer}")
            Fact("Deal volume", track.volume)
            FlowRow(
                Modifier.semantics(mergeDescendants = true) {}, Arrangement.spacedBy(12.dp), itemVerticalAlignment = Alignment.Bottom,
            ) {
                Fact("Rating", track.rating())
                track.stars?.let { Stars(it, track.starsLabel.orEmpty()) }
            }
            Fact("First reply to inquiries", track.responseTime)
            if (profile.buyer?.proofOfFunds == true) Fact("Funds", "Proof of funds verified")
        }
    }
    if (track.recentDeals.isNotEmpty()) {
        SectionTitle("Completed deals")
        track.recentDeals.forEach { Text("${it.line} · ${it.completedAt.shortDate()}") }
    }
}

/** Five stars filled to the rating. */
@Composable
private fun Stars(filled: Int, spoken: String) {
    Row(Modifier.clearAndSetSemantics { contentDescription = spoken }) {
        for (star in 1..5) {
            Icon(
                if (star <= filled) Icons.Rounded.Star else Icons.Rounded.StarBorder, null, Modifier.size(18.dp),
                tint = if (star <= filled) Color(0xFFF59E0A) else MaterialTheme.colorScheme.outline,
            )
        }
    }
}

@Composable
private fun Buyer(buyer: PublicBuyer) {
    val navigator = LocalNavigator.current
    SectionTitle("Buyer")
    if (buyer.kindLine.isNotEmpty()) Text(buyer.kindLine)
    if (buyer.about.isNotEmpty()) Text(buyer.about)
    buyer.budget()?.let { Text(it) }
    if (buyer.categoryLabels.isNotEmpty()) {
        Tags(
            buyer.categoryLabels,
            Modifier.clearAndSetSemantics { contentDescription = "Categories they buy: ${buyer.categoryLabels.joinToString(", ")}" },
        )
    }
    buyer.businessModelsText?.let { Quiet(it) }
    buyer.proofText?.let { Text(it, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Medium) }
    if (buyer.links.isNotEmpty()) {
        FlowRow {
            buyer.links.forEach { (label, url) ->
                LinkButton(label, { navigator.openUrl(url) }, Modifier.semantics { contentDescription = "$label, opens in your browser" })
            }
        }
    }
}

/** One published review. The person reviewed can reply once, publicly, and report it to staff. */
@Composable
private fun ReviewCard(review: Review, state: ProfileState, vm: ProfileViewModel) {
    val core = LocalCore.current
    val navigator = LocalNavigator.current
    PeCard {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Avatar(review.reviewerName, core.imageUrl(review.reviewerAvatarUrl))
                Column {
                    LinkButton(
                        review.reviewerName, { navigator.go(ProfileRoute(review.reviewerId)) },
                        Modifier.semantics { contentDescription = "${review.reviewerName}, open their profile" },
                    )
                    Quiet(review.context)
                    Quiet(review.date.shortDate())
                    Stars(review.rating.coerceIn(0, 5), "${review.rating} out of 5")
                }
            }
            if (review.scores.isNotEmpty()) Quiet(review.scores)
            if (review.body.isNotEmpty()) Text(review.body)
            review.reply?.let { reply ->
                Surface(Modifier.fillMaxWidth(), MaterialTheme.shapes.medium, MaterialTheme.colorScheme.surfaceContainerHigh) {
                    Column(Modifier.padding(12.dp).semantics(mergeDescendants = true) {}, Arrangement.spacedBy(4.dp)) {
                        Text("Reply · ${reply.createdAt.shortDate()}", style = MaterialTheme.typography.labelLarge)
                        Text(reply.body)
                    }
                }
            }
            if (review.id in state.reported) SuccessText("Thanks. Our team will look at this review.")
            val form = state.answer?.takeIf { it.reviewId == review.id && vm.isMine(state) }
            if (form != null) {
                AnswerFields(form, vm)
            } else {
                FlowRow {
                    val free = state.answer?.sending != true
                    if (vm.canReply(state, review)) LinkButton("Reply publicly", { vm.answer(review, AnswerKind.Reply) }, enabled = free)
                    if (vm.canReport(state, review)) LinkButton("Report this review", { vm.answer(review, AnswerKind.Report) }, enabled = free)
                }
            }
        }
    }
}

@Composable
private fun AnswerFields(form: AnswerForm, vm: ProfileViewModel) {
    val isReply = form.kind == AnswerKind.Reply
    val focus = remember { FocusRequester() }
    LaunchedEffect(form.reviewId, form.kind) { focus.requestFocus() }
    OutlinedTextField(
        form.text, vm::edit, Modifier.fillMaxWidth().focusRequester(focus),
        readOnly = form.sending,
        label = { Text(if (isReply) "Your public reply" else "What is wrong with this review?") },
        minLines = 3,
        maxLines = 8,
        isError = form.problem != null,
        supportingText = {
            Text(
                form.problem ?: if (isReply) "One only, and it can't be edited. At most 1,000 characters."
                else "Only our team sees this. At most 1,000 characters.",
            )
        },
        keyboardOptions = KeyboardOptions(KeyboardCapitalization.Sentences),
    )
    PeButton(if (isReply) "Post reply" else "Send report", vm::submit, busy = form.sending)
    LinkButton("Cancel", vm::closeAnswer, enabled = !form.sending)
}
