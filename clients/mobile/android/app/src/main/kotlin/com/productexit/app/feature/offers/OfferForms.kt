package com.productexit.app.feature.offers

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SignedInOnly
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.listing.ACKNOWLEDGEMENT
import com.productexit.app.feature.listing.Ask
import com.productexit.app.feature.listing.CheckRow
import com.productexit.app.feature.listing.Choice
import com.productexit.app.feature.listing.DonePage
import com.productexit.app.feature.listing.Field
import com.productexit.app.feature.listing.FormPage
import com.productexit.app.feature.listing.Gap
import com.productexit.app.feature.listing.LinkButton
import com.productexit.app.feature.listing.ListingDetail
import com.productexit.app.feature.listing.NoticeText
import com.productexit.app.feature.listing.RequirementsNotice
import com.productexit.app.feature.listing.SendButton
import com.productexit.app.feature.listing.SendStatus
import com.productexit.app.feature.listing.announced
import com.productexit.app.feature.listing.shownName
import com.productexit.app.feature.listing.takesBids
import com.productexit.app.ui.BuyerProfileRoute
import com.productexit.app.ui.LegalKind
import com.productexit.app.ui.LegalRoute
import com.productexit.app.ui.LocalNavigator
import java.time.Instant
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay

@Composable
private fun TermsLink() {
    val navigator = LocalNavigator.current
    LinkButton("Read the Terms", { navigator.go(LegalRoute(LegalKind.Terms)) })
}

@Composable
private fun Note(text: String) = Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)

@Composable
fun OfferFormScreen(viewModel: OfferFormViewModel, atAskingPrice: Boolean) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    FormPage(
        if (atAskingPrice) "Buy at asking price" else "Make an offer", state.hasEntries, state.status.isWorking, "Discard this offer?",
    ) { modifier ->
        SignedInOnly("Sign in to make an offer.", modifier) {
            if (state.status == SendStatus.Sent) return@SignedInOnly DonePage("Your offer is with the seller.", modifier)
            LoadableContent(state.page, viewModel::retry, modifier, errorTitle = "Couldn't load this listing") { subject ->
                if (subject.closed != null && state.status == SendStatus.Editing) {
                    return@LoadableContent Message(
                        "You can't make an offer now", listOfNotNull(state.problems.notice, subject.closed).joinToString(" "),
                        modifier.fillMaxSize(), Action("Back to the listing", navigator::back),
                    )
                }
                FormColumn(modifier) {
                    Text(subject.name, style = MaterialTheme.typography.titleLarge)
                    state.nudge?.let {
                        Banner(it, tone = Tone.Brand)
                        PeButton("Finish your buyer profile", { navigator.go(BuyerProfileRoute) }, kind = ButtonKind.Outline)
                    }
                    if (atAskingPrice) {
                        Text("Offer the full asking price of ${subject.askingPrice}. The seller confirms, then you both sign the agreements.")
                    } else {
                        Field(
                            "Your offer (${subject.currency})", state.amountText, viewModel::setAmount, hint = state.amountHint,
                            problem = state.problems[OfferField.Amount], keyboard = KeyboardType.Decimal, enabled = !state.status.isWorking,
                        )
                    }
                    if (subject.saleTypes.isNotEmpty()) {
                        Choice(
                            "How would you like to buy it?",
                            subject.saleTypes.map {
                                it to if (it == SaleType.Share) "Share sale: the company itself changes hands. Starts with a letter of intent."
                                else "Asset sale: the business's assets change hands."
                            },
                            state.saleType, viewModel::setSaleType, state.problems[OfferField.SaleType],
                        )
                    }
                    Field(
                        "Note to the seller (optional)", state.message, viewModel::setMessage, hint = "Up to 2,000 characters.",
                        problem = state.problems[OfferField.Message], lines = 4, enabled = !state.status.isWorking,
                    )
                    CheckRow(ACKNOWLEDGEMENT, state.acknowledged, viewModel::setAcknowledged, state.problems[OfferField.Acknowledgement])
                    TermsLink()
                    NoticeText(state.problems.notice)
                    RequirementsNotice(state.problems.requirements)
                    SendButton("Send offer", state.status, viewModel::review, viewModel::checkAgain)
                }
            }
        }
    }
    Ask(state.confirming, viewModel::send, viewModel::dismissConfirmation)
}

@Composable
fun CounterScreen(viewModel: CounterViewModel) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val name = (state.offer as? Loadable.Loaded)?.value?.productName
    FormPage(
        if (name == null) "Counter-offer" else "Counter $name", state.hasEntries, state.status.isWorking, "Discard this counter-offer?",
    ) { modifier ->
        SignedInOnly("Sign in to answer the seller.", modifier) {
            if (state.status == SendStatus.Sent) return@SignedInOnly DonePage("Your counter-offer is with the seller.", modifier)
            LoadableContent(state.offer, viewModel::retry, modifier) { offer ->
                val fields = state.fields
                val problems = state.problems
                val open = !state.status.isWorking
                FormColumn(modifier) {
                    Field(
                        "Your price (${offer.currency})", fields.amount, { viewModel.edit(OfferField.Amount) { copy(amount = it) } },
                        state.amountHint, problems[OfferField.Amount], keyboard = KeyboardType.Decimal, enabled = open,
                    )
                    Field(
                        "Inspection period, days (optional)", fields.inspection,
                        { viewModel.edit(OfferField.Inspection) { copy(inspection = it) } },
                        state.inspectionHint, problems[OfferField.Inspection], keyboard = KeyboardType.Number, enabled = open,
                    )
                    Field(
                        "Post-sale support, days (optional)", fields.support, { viewModel.edit(OfferField.Support) { copy(support = it) } },
                        "0 to 365. Blank keeps the listing's own.", problems[OfferField.Support], keyboard = KeyboardType.Number, enabled = open,
                    )
                    Field(
                        "Message (optional)", fields.message, { viewModel.edit(OfferField.Message) { copy(message = it) } },
                        "Up to 2,000 characters.", problems[OfferField.Message], lines = 3, enabled = open,
                    )
                    Field(
                        "Terms (optional)", fields.termsNote, { viewModel.edit(OfferField.TermsNote) { copy(termsNote = it) } },
                        "Anything else this price includes.", problems[OfferField.TermsNote], lines = 3, enabled = open,
                    )
                    Field(
                        "Open for (days)", fields.expires, { viewModel.edit(OfferField.Expiry) { copy(expires = it) } },
                        "1 to 30. It lapses if nobody answers in time.", problems[OfferField.Expiry], keyboard = KeyboardType.Number, enabled = open,
                    )
                    Note("The seller can accept, decline or counter back.")
                    NoticeText(problems.notice)
                    RequirementsNotice(problems.requirements)
                    SendButton("Send counter-offer", state.status, viewModel::review, viewModel::checkAgain)
                }
            }
        }
    }
    Ask(state.confirming, viewModel::send, viewModel::dismissConfirmation)
}

@Composable
fun BidScreen(viewModel: BidViewModel) {
    val page by viewModel.page.collectAsStateWithLifecycle()
    val state by viewModel.state.collectAsStateWithLifecycle()
    val owner = LocalLifecycleOwner.current
    val live = (page as? Loadable.Loaded)?.value?.takesBids == true
    LaunchedEffect(live) { if (live) owner.repeatOnLifecycle(Lifecycle.State.RESUMED) { viewModel.followClock() } }
    FormPage("Place a bid", state.amountText.isNotBlank(), state.placing, "Discard this bid?") { modifier ->
        SignedInOnly("Sign in to bid.", modifier) {
            LoadableContent(page, { viewModel.refresh(pulled = true) }, modifier, errorTitle = "Couldn't load this listing") { listing ->
                BidForm(viewModel, state, listing, (page as? Loadable.Loaded)?.refreshError, modifier)
            }
        }
    }
    Ask(state.confirming, viewModel::confirm, viewModel::dismissConfirmation, dismiss = "Not now")
}

@Composable
private fun BidForm(viewModel: BidViewModel, state: BidState, listing: ListingDetail, refreshError: String?, modifier: Modifier) {
    val now by produceState(Instant.now()) {
        while (true) {
            delay(1.seconds)
            value = Instant.now()
        }
    }
    val auction = viewModel.view(listing, now)
    FormColumn(modifier) {
        Text(listing.shownName, style = MaterialTheme.typography.titleLarge)
        ErrorText(refreshError?.let { "Couldn't refresh. $it" })
        PeCard {
            Gap {
                Column(Modifier.semantics(mergeDescendants = true) {}) {
                    Note(auction.currentLabel)
                    Text(auction.current, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.ExtraBold)
                }
                auction.clock?.let { clock ->
                    Column(Modifier.semantics(mergeDescendants = true) {}) {
                        Note("Time left")
                        Text(
                            clock, Modifier.semantics { contentDescription = auction.spokenClock ?: clock },
                            style = MaterialTheme.typography.titleLarge,
                        )
                        auction.ends?.let { Note(it) }
                    }
                }
                auction.standing?.let { Banner(it, Modifier.announced(), if (auction.leading) Tone.Good else Tone.Amber) }
            }
        }
        state.result?.let { Banner(it, Modifier.announced(), Tone.Brand) }
        if (!auction.isLive) {
            Banner(auction.endedText)
            NoticeText(state.notice)
            return@FormColumn
        }
        Field(
            "Your bid (${listing.currency})", state.amountText, viewModel::setAmount,
            hint = "${auction.minimum}. Leave it empty to bid the minimum.", problem = state.amountProblem,
            keyboard = KeyboardType.Number, placeholder = auction.placeholder, enabled = !state.placing,
        )
        CheckRow(ACKNOWLEDGEMENT, state.acknowledged, viewModel::setAcknowledged, state.acknowledgementProblem)
        TermsLink()
        Note(BidViewModel.NOTES)
        NoticeText(state.notice)
        RequirementsNotice(state.requirements)
        PeButton("Place bid", viewModel::review, busy = state.placing)
    }
}
