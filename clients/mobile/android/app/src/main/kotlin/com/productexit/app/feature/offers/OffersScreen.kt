package com.productexit.app.feature.offers

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.core.formatMoney
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.TabScreen
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.common.rememberNow
import com.productexit.app.feature.listing.Ask
import com.productexit.app.feature.listing.FormPage
import com.productexit.app.feature.listing.Gap
import com.productexit.app.feature.listing.LinkButton
import com.productexit.app.feature.listing.NoticeText
import com.productexit.app.feature.listing.OnReturn
import com.productexit.app.feature.listing.RequirementsNotice
import com.productexit.app.feature.listing.announced
import com.productexit.app.feature.listing.pagePadding
import com.productexit.app.ui.BrowseRoute
import com.productexit.app.ui.LegalKind
import com.productexit.app.ui.LegalRoute
import com.productexit.app.ui.ListingRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.OfferThreadRoute

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun OffersScreen(viewModel: OffersViewModel) = TabScreen("Offers") { modifier ->
    SignedInOnly("Sign in to see the offers you've made.", modifier) {
        val state by viewModel.state.collectAsStateWithLifecycle()
        val navigator = LocalNavigator.current
        val now = rememberNow()
        OnReturn { viewModel.refresh() }
        LoadableContent(state, viewModel::refresh, modifier, errorTitle = "Couldn't load your offers") { offers ->
            val loaded = state as? Loadable.Loaded
            PullToRefreshBox(loaded?.refreshing == true, { viewModel.refresh(pulled = true) }, modifier) {
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(pagePadding), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                    loaded?.refreshError?.let { item { ErrorText("This may be out of date. $it") } }
                    if (offers.isEmpty()) {
                        item {
                            Message(
                                "No offers yet", "Open a listing in Browse and choose Make an offer. Every negotiation you start shows here.",
                                Modifier.fillParentMaxSize(), Action("Browse listings") { navigator.tab(BrowseRoute) },
                            )
                        }
                    }
                    items(offers, { it.threadId }) { offer ->
                        val words = OfferThreadSummary(offer, now)
                        PeCard(onClick = { navigator.go(OfferThreadRoute(offer.threadId)) }) {
                            Text(words.title, style = MaterialTheme.typography.titleMedium)
                            Text(words.amount, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
                            Text(words.status, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            words.due?.let { Text(it, style = MaterialTheme.typography.bodyMedium) }
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun OfferThreadScreen(viewModel: OfferThreadViewModel) {
    val state by viewModel.thread.collectAsStateWithLifecycle()
    val answer by viewModel.answer.collectAsStateWithLifecycle()
    val feeLine by viewModel.feeLine.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    OnReturn { viewModel.refresh() }
    val opened = answer.openedDeal
    LaunchedEffect(opened) {
        if (opened != null) {
            viewModel.dealShown()
            navigator.openPath("/deals/$opened")
        }
    }
    FormPage("Offer", hasEntries = false, busy = answer.working != null) { modifier ->
        SignedInOnly("Sign in to see this offer.", modifier) {
            LoadableContent(state, viewModel::refresh, modifier, errorTitle = "Couldn't load this offer") { thread ->
                val loaded = state as? Loadable.Loaded
                PullToRefreshBox(loaded?.refreshing == true, { viewModel.refresh(pulled = true) }, modifier) {
                    if (thread == null) {
                        Message(
                            "Offer not found", "It may have been removed. Pull to refresh the list of your offers.",
                            Modifier.fillMaxSize().verticalScroll(rememberScrollState()),
                        )
                    } else {
                        Thread(viewModel, thread, answer, feeLine, loaded?.refreshError)
                    }
                }
            }
        }
    }
}

@Composable
private fun Thread(viewModel: OfferThreadViewModel, thread: OfferThread, answer: AnswerState, feeLine: String?, refreshError: String?) {
    val navigator = LocalNavigator.current
    val now = rememberNow()
    val words = OfferThreadSummary(thread, now)
    val actions = viewModel.actions(thread, answer)
    val theirMove = OfferAction.Accept in actions
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(pagePadding),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        ErrorText(refreshError?.let { "This may be out of date. $it" })
        PeCard {
            Gap {
                SectionTitle(words.title)
                Text(words.amount, style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.ExtraBold)
                Text(words.status, color = muted)
                words.due?.let { Text(it) }
                LinkButton("Open the listing", { navigator.go(ListingRoute(thread.listingId)) })
            }
        }
        answer.result?.let { Banner(it, Modifier.announced(), Tone.Good) }
        NoticeText(answer.notice)
        RequirementsNotice(answer.requirements)
        thread.dealId?.let { deal -> PeButton("Open your deal room", { navigator.openPath("/deals/$deal") }) }
        if (answer.unconfirmed != null) {
            PeButton("Check again", { viewModel.checkAgain(thread) }, busy = answer.working != null)
        }
        if (theirMove) {
            PeCard {
                Gap {
                    SectionTitle("The seller countered with ${formatMoney(thread.amountCents, thread.currency)}")
                    PeButton("Accept", { viewModel.ask(OfferAction.Accept) }, busy = answer.working == OfferAction.Accept)
                    PeButton("Counter back", { navigator.go(CounterRoute(thread.threadId)) }, kind = ButtonKind.Outline, enabled = answer.working == null)
                    PeButton("Decline", { viewModel.ask(OfferAction.Decline) }, kind = ButtonKind.Danger, busy = answer.working == OfferAction.Decline)
                    feeLine?.let {
                        SectionTitle("Fees")
                        Text(it)
                        LinkButton("Full fee terms", { navigator.go(LegalRoute(LegalKind.Fees)) })
                    }
                }
            }
        }
        if (OfferAction.Withdraw in actions) {
            PeButton("Withdraw offer", { viewModel.ask(OfferAction.Withdraw) }, kind = ButtonKind.Danger, busy = answer.working == OfferAction.Withdraw)
        }
        PeCard {
            Gap {
                SectionTitle("History")
                words.history.forEachIndexed { index, step ->
                    if (index > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    Text(step.line, fontWeight = if (step.isMine) null else FontWeight.SemiBold)
                    step.message?.let { Text(it, color = muted) }
                    step.termsNote?.let { Text("Terms: $it", color = muted) }
                }
            }
        }
    }
    // What they are asked about stays the same while the question is open, even when a newer proposal is read.
    val asked = remember(answer.asking) { thread }
    Ask(
        answer.asking?.let { viewModel.confirmation(it, asked) }, { viewModel.confirm(asked) }, viewModel::dismiss, dismiss = "Not now",
        danger = answer.asking != OfferAction.Accept,
    )
}
