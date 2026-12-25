package com.productexit.app.feature.offers

import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.isGone
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import com.productexit.app.feature.listing.Confirmation
import com.productexit.app.feature.listing.Draft
import com.productexit.app.feature.listing.FormProblems
import com.productexit.app.feature.listing.ListingContent
import com.productexit.app.feature.listing.ListingDetail
import com.productexit.app.feature.listing.PersonalViewModel
import com.productexit.app.feature.listing.SendStatus
import com.productexit.app.feature.listing.shownName
import java.time.Instant
import java.util.Locale
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class OfferFormState(
    val page: Loadable<Subject> = Loadable.Loading,
    val amountText: String = "",
    /** "That's $120,000. The asking price is $132,000." */
    val amountHint: String = "",
    val message: String = "",
    val saleType: SaleType = SaleType.Asset,
    val acknowledged: Boolean = false,
    val status: SendStatus = SendStatus.Editing,
    val problems: FormProblems = FormProblems(),
    val confirming: Confirmation? = null,
    /** Until their first offer, an unfinished buyer profile is pointed out. */
    val nudge: String? = null,
    /** Leaving would lose what they typed. */
    val hasEntries: Boolean = false,
) {
    /** @param closed why no offer can be made on it now, such as one they already made */
    data class Subject(
        val name: String,
        val currency: String,
        val askingPrice: String,
        /** Empty unless the seller takes both. */
        val saleTypes: List<SaleType>,
        val closed: String?,
    )
}

/** Making an offer, or buying at the asking price. The listing's page reads itself again when this closes. */
class OfferFormViewModel(
    private val atAskingPrice: Boolean,
    /** Reads the listing, without counting a visit. */
    private val load: suspend () -> ListingDetail,
    private val api: OffersApi,
    person: Flow<String?>,
    draft: Draft,
    private val locale: Locale = Locale.getDefault(),
) : PersonalViewModel(person, draft) {
    private val typed = draft
    private val _state = MutableStateFlow(OfferFormState())
    val state: StateFlow<OfferFormState> = _state.asStateFlow()
    private var listing: ListingDetail? = null

    init {
        follow()
    }

    override fun reset(userId: String?) {
        listing = null
        _state.value = OfferFormState()
        if (userId == null) return
        retry()
        act {
            // Only a hint: without it the form works.
            val nudge = try { api.firstOfferNudge() } catch (_: ApiException) { null }
            _state.update { it.copy(nudge = nudge) }
        }
    }

    fun retry() {
        _state.update { it.copy(page = Loadable.Loading) }
        act {
            try {
                show(load())
            } catch (e: ApiException) {
                _state.update { it.copy(page = Loadable.Failed(e.userMessage(), e.isGone)) }
            }
        }
    }

    private fun show(fresh: ListingDetail) {
        val first = listing == null
        listing = fresh
        val accepted = fresh.saleTypesAccepted.filter { it != SaleType.Unknown }
        val closed = when (val offer = ListingContent(fresh, Instant.now(), locale).actions.offer) {
            ListingContent.Offer.Open -> null
            is ListingContent.Offer.Pending -> offer.text
            is ListingContent.Offer.YourDeal -> "Your deal on this listing is open."
            ListingContent.Offer.YourListing -> "This is your listing."
            is ListingContent.Offer.Closed -> offer.text
            is ListingContent.Offer.Bidding -> "This listing takes bids, not offers."
        }
        _state.update {
            it.copy(
                page = Loadable.Loaded(
                    OfferFormState.Subject(
                        fresh.shownName, fresh.currency, formatMoney(fresh.askingPriceCents, fresh.currency, locale),
                        if (accepted.size > 1) accepted else emptyList(), closed,
                    ),
                ),
            )
        }
        if (!first) return
        _state.update {
            it.copy(
                amountText = typed[AMOUNT] ?: initialAmount(),
                message = typed[MESSAGE].orEmpty(),
                saleType = if (accepted.size == 1) accepted.single()
                else SaleType.entries.firstOrNull { type -> type.wire == typed[SALE_TYPE] && type in accepted } ?: SaleType.Asset,
            )
        }
        refreshHints()
    }

    fun setAmount(text: String) {
        typed[AMOUNT] = text
        _state.update { it.copy(amountText = text, problems = it.problems.without(OfferField.Amount)) }
        refreshHints()
    }

    fun setMessage(text: String) {
        typed[MESSAGE] = text
        _state.update { it.copy(message = text, problems = it.problems.without(OfferField.Message)) }
        refreshHints()
    }

    fun setSaleType(type: SaleType) {
        typed[SALE_TYPE] = type.wire
        _state.update { it.copy(saleType = type, problems = it.problems.without(OfferField.SaleType)) }
    }

    fun setAcknowledged(on: Boolean) =
        _state.update { it.copy(acknowledged = on, problems = it.problems.without(OfferField.Acknowledgement)) }

    private fun initialAmount() = listing?.let { AmountText.text(it.askingPriceCents, it.currency, locale) }.orEmpty()

    private fun refreshHints() {
        val listing = listing ?: return
        _state.update {
            it.copy(
                amountHint = listOfNotNull(
                    amountPreview(it.amountText, listing.currency, locale),
                    "The asking price is ${formatMoney(listing.askingPriceCents, listing.currency, locale)}.",
                ).joinToString(" "),
                hasEntries = it.message.isNotBlank() || (!atAskingPrice && it.amountText != initialAmount()),
            )
        }
    }

    /** Marks what is wrong, or asks for a yes with the amount in words. */
    fun review() {
        val now = _state.value
        val listing = listing ?: return
        if (now.status != SendStatus.Editing) return
        val (offer, problems) = validate(now, listing)
        _state.update { it.copy(problems = FormProblems(problems), confirming = null) }
        if (offer == null) return
        val money = formatMoney(offer.amountCents, listing.currency, locale)
        val words = amountInWords(offer.amountCents, listing.currency, locale)
        val after = "The seller can accept, decline or counter it."
        val asked = if (atAskingPrice) {
            Confirmation("Offer the asking price of $money?", "You offer the full asking price, $words, for ${listing.shownName}. $after", "Offer $money")
        } else {
            Confirmation("Send an offer of $money?", "You offer $words for ${listing.shownName}. $after", "Send offer")
        }
        _state.update { it.copy(confirming = asked) }
    }

    fun dismissConfirmation() = _state.update { it.copy(confirming = null) }

    /** Sends the offer once, however often it is tapped. */
    fun send() {
        val now = _state.value
        val listing = listing ?: return
        if (now.status != SendStatus.Editing || now.confirming == null) return
        val offer = validate(now, listing).first ?: return review()
        _state.update { it.copy(status = SendStatus.Sending, confirming = null, problems = FormProblems()) }
        act {
            try {
                api.make(listing.id, offer)
                sent()
            } catch (e: ApiException) {
                if (e.mayHaveWorked) confirm() else refused(e)
            }
        }
    }

    /** While unconfirmed: asks the server again whether the offer arrived. */
    fun checkAgain() {
        if (_state.value.status != SendStatus.Unconfirmed) return
        _state.update { it.copy(status = SendStatus.Checking) }
        act { confirm() }
    }

    private suspend fun confirm() {
        _state.update { it.copy(status = SendStatus.Checking) }
        val fresh = try {
            load()
        } catch (_: ApiException) {
            _state.update {
                it.copy(
                    status = SendStatus.Unconfirmed,
                    problems = FormProblems.notice("We couldn't tell whether your offer reached the seller. Check again before sending another."),
                )
            }
            return
        }
        if (fresh.viewer?.pendingOffer != null || fresh.viewer?.dealId != null) return sent()
        show(fresh)
        _state.update {
            it.copy(status = SendStatus.Editing, problems = FormProblems.notice("Your offer didn't reach the seller. You can send it again."))
        }
    }

    private suspend fun refused(e: ApiException) {
        val requirements = Requirements.of(e)
        val problems = if (requirements != null) FormProblems(requirements = requirements) else FormProblems(mapOf(offerField(e) to e.offerMessage()))
        _state.update { it.copy(status = SendStatus.Editing, problems = problems) }
        // Refused because the listing changed under them: show how it is now.
        if (e.code != ErrorCode.VALIDATION_FAILED && requirements == null) {
            try { show(load()) } catch (_: ApiException) { /* the refusal is what they need to read */ }
        }
    }

    private fun sent() {
        typed.clear()
        _state.update { it.copy(status = SendStatus.Sent, problems = FormProblems(), hasEntries = false) }
    }

    private fun validate(now: OfferFormState, listing: ListingDetail): Pair<MakeOffer?, Map<OfferField, String>> {
        val amount = if (atAskingPrice) listing.askingPriceCents else AmountText.cents(now.amountText, listing.currency, locale)
        val note = now.message.trim()
        val problems = buildMap {
            if (!atAskingPrice) amountProblem(amount, listing.currency, locale)?.let { put(OfferField.Amount, it) }
            lengthProblem(note, MAX_MESSAGE)?.let { put(OfferField.Message, it) }
            if (!now.acknowledged) put(OfferField.Acknowledgement, "Tick this to send your offer.")
        }
        val offer = if (problems.isNotEmpty() || amount == null) null
        else MakeOffer(amount, note, listing.currency, SaleType.Share.takeIf { now.saleType == it })
        return offer to problems
    }

    companion object {
        const val MAX_MESSAGE = 2000
        private const val AMOUNT = "amount"
        private const val MESSAGE = "message"
        private const val SALE_TYPE = "saleType"
    }
}
