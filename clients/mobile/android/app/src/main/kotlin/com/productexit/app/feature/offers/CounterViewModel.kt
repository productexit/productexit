package com.productexit.app.feature.offers

import com.productexit.app.core.PublicSettings
import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import com.productexit.app.feature.listing.Confirmation
import com.productexit.app.feature.listing.Draft
import com.productexit.app.feature.listing.FormProblems
import com.productexit.app.feature.listing.PersonalViewModel
import com.productexit.app.feature.listing.SendStatus
import com.productexit.app.model.AssetType
import java.util.Locale
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** What they typed, as text. A blank term keeps the listing's own. */
data class CounterFields(
    val amount: String = "",
    val inspection: String = "",
    val support: String = "",
    val message: String = "",
    val termsNote: String = "",
    val expires: String = DEFAULT_EXPIRY,
) {
    companion object {
        const val DEFAULT_EXPIRY = "7"
    }
}

data class CounterState(
    /** The seller's counter being answered. */
    val offer: Loadable<OfferThread> = Loadable.Loading,
    val fields: CounterFields = CounterFields(),
    /** "That's $140,000. Currently $143,000." */
    val amountHint: String = "",
    /** The shortest inspection that can be asked for. */
    val minInspectionDays: Int = 7,
    val status: SendStatus = SendStatus.Editing,
    val problems: FormProblems = FormProblems(),
    val confirming: Confirmation? = null,
    val hasEntries: Boolean = false,
) {
    val inspectionHint get() = "$minInspectionDays to $MAX_INSPECTION_DAYS. Blank keeps the listing's own."

    companion object {
        /** Escrow.com's cap. */
        const val MAX_INSPECTION_DAYS = 30
    }
}

/** A counter-offer to the seller's: a price, terms, a note, and how long it stays open. */
class CounterViewModel(
    private val threadId: String,
    private val api: OffersApi,
    private val settings: suspend () -> PublicSettings,
    person: Flow<String?>,
    draft: Draft,
    private val locale: Locale = Locale.getDefault(),
) : PersonalViewModel(person, draft) {
    private val typed = draft
    private val _state = MutableStateFlow(CounterState())
    val state: StateFlow<CounterState> = _state.asStateFlow()

    /** What the last send carried: it is what the server is asked about, whatever has been typed since. */
    private var lastSent: Counter? = null

    init {
        follow()
    }

    override fun reset(userId: String?) {
        _state.value = CounterState()
        if (userId != null) retry()
    }

    fun retry() {
        _state.update { it.copy(offer = Loadable.Loading) }
        act {
            val offer = try {
                find()
            } catch (e: ApiException) {
                return@act _state.update { it.copy(offer = Loadable.Failed(e.userMessage())) }
            }
            if (offer == null || offer.status != OfferStatus.Pending || offer.awaiting != OfferSide.Buyer) {
                return@act _state.update { it.copy(offer = Loadable.Failed(CHANGED, gone = true)) }
            }
            // The platform's default when it can't be read: the server checks it too.
            val platform = try { settings().minInspectionDays } catch (_: ApiException) { PublicSettings().minInspectionDays }
            show(offer, platform)
        }
    }

    private suspend fun find() = api.mine().firstOrNull { it.has(threadId) }

    private fun show(offer: OfferThread, platformMinimum: Int) {
        // Typed for an older proposal: the price it answered is gone.
        if (typed[OFFER] != offer.id) typed.clear()
        typed[OFFER] = offer.id
        val initial = CounterFields(amount = AmountText.text(offer.amountCents, offer.currency, locale))
        _state.update {
            it.copy(
                offer = Loadable.Loaded(offer),
                minInspectionDays = shortestInspection(platformMinimum, offer.assetType),
                fields = CounterFields(
                    typed["amount"] ?: initial.amount, typed["inspection"] ?: initial.inspection, typed["support"] ?: initial.support,
                    typed["message"] ?: initial.message, typed["termsNote"] ?: initial.termsNote, typed["expires"] ?: initial.expires,
                ),
            )
        }
        refreshHints()
    }

    /** @param field the one that changed, whose problem goes */
    fun edit(field: OfferField, change: CounterFields.() -> CounterFields) {
        val fields = _state.value.fields.change()
        typed["amount"] = fields.amount
        typed["inspection"] = fields.inspection
        typed["support"] = fields.support
        typed["message"] = fields.message
        typed["termsNote"] = fields.termsNote
        typed["expires"] = fields.expires
        _state.update { it.copy(fields = fields, problems = it.problems.without(field)) }
        refreshHints()
    }

    private fun refreshHints() {
        val offer = current() ?: return
        _state.update {
            it.copy(
                amountHint = listOfNotNull(
                    amountPreview(it.fields.amount, offer.currency, locale), "Currently ${formatMoney(offer.amountCents, offer.currency, locale)}.",
                ).joinToString(" "),
                hasEntries = it.fields != CounterFields(amount = AmountText.text(offer.amountCents, offer.currency, locale)),
            )
        }
    }

    private fun current() = (_state.value.offer as? Loadable.Loaded)?.value

    /** Marks what is wrong, or asks for a yes with the amount in words. */
    fun review() {
        val offer = current() ?: return
        if (_state.value.status != SendStatus.Editing) return
        val (counter, problems) = validate(offer)
        _state.update { it.copy(problems = FormProblems(problems), confirming = null) }
        if (counter == null) return
        val days = counter.expiresInDays ?: return
        _state.update {
            it.copy(
                confirming = Confirmation(
                    "Counter with ${formatMoney(counter.amountCents, offer.currency, locale)}?",
                    "You propose ${amountInWords(counter.amountCents, offer.currency, locale)} instead of " +
                        "${formatMoney(offer.amountCents, offer.currency, locale)}. It stays open for $days ${if (days == 1) "day" else "days"}.",
                    "Send counter-offer",
                ),
            )
        }
    }

    fun dismissConfirmation() = _state.update { it.copy(confirming = null) }

    /** Sends it once, however often it is tapped. */
    fun send() {
        val offer = current() ?: return
        if (_state.value.status != SendStatus.Editing || _state.value.confirming == null) return
        val counter = validate(offer).first ?: return review()
        lastSent = counter
        _state.update { it.copy(status = SendStatus.Sending, confirming = null, problems = FormProblems()) }
        act {
            try {
                api.counter(offer.id, counter)
                sent()
            } catch (e: ApiException) {
                if (e.mayHaveWorked) confirm(offer, counter) else refused(e)
            }
        }
    }

    fun checkAgain() {
        val offer = current() ?: return
        val counter = lastSent ?: return
        if (_state.value.status != SendStatus.Unconfirmed) return
        act { confirm(offer, counter) }
    }

    private suspend fun confirm(offer: OfferThread, counter: Counter) {
        _state.update { it.copy(status = SendStatus.Checking) }
        val fresh = try {
            find()
        } catch (_: ApiException) {
            return _state.update {
                it.copy(
                    status = SendStatus.Unconfirmed,
                    problems = FormProblems.notice("We couldn't tell whether your counter-offer reached the seller. Check again before sending another."),
                )
            }
        }
        val pending = fresh?.takeIf { it.status == OfferStatus.Pending }
        when {
            pending?.id == offer.id -> _state.update {
                it.copy(status = SendStatus.Editing, problems = FormProblems.notice("Your counter-offer didn't reach the seller. You can send it again."))
            }
            pending != null && pending.awaiting == OfferSide.Seller && pending.amountCents == counter.amountCents -> sent()
            // Answered, withdrawn or expired meanwhile: it can't be sent as it was.
            else -> _state.update { it.copy(status = SendStatus.Editing, offer = Loadable.Failed(CHANGED, gone = true)) }
        }
    }

    private suspend fun refused(e: ApiException) {
        val requirements = Requirements.of(e)
        val problems = if (requirements != null) FormProblems(requirements = requirements) else FormProblems(mapOf(offerField(e) to e.offerMessage()))
        _state.update { it.copy(status = SendStatus.Editing, problems = problems) }
        if (e.code == ErrorCode.VALIDATION_FAILED || requirements != null) return
        // Refused because the negotiation moved on: this form has nothing left to answer.
        val fresh = try { find() } catch (_: ApiException) { return }
        if (fresh?.id != current()?.id || fresh?.status != OfferStatus.Pending) {
            _state.update { it.copy(offer = Loadable.Failed("${e.offerMessage()} $CHANGED", gone = true)) }
        }
    }

    private fun sent() {
        typed.clear()
        _state.update { it.copy(status = SendStatus.Sent, problems = FormProblems(), hasEntries = false) }
    }

    private fun validate(offer: OfferThread): Pair<Counter?, Map<OfferField, String>> {
        val now = _state.value
        val fields = now.fields
        val shortest = now.minInspectionDays
        val longest = CounterState.MAX_INSPECTION_DAYS
        val amount = AmountText.cents(fields.amount, offer.currency, locale)
        val inspection = days(fields.inspection, shortest..longest)
        val support = days(fields.support, 0..365)
        val expires = days(fields.expires, 1..30)
        val message = fields.message.trim()
        val terms = fields.termsNote.trim()
        val problems = buildMap {
            amountProblem(amount, offer.currency, locale)?.let { put(OfferField.Amount, it) }
            if (inspection == null && fields.inspection.isNotBlank()) put(OfferField.Inspection, "Enter $shortest to $longest days, or leave it blank.")
            if (support == null && fields.support.isNotBlank()) put(OfferField.Support, "Enter 0 to 365 days, or leave it blank.")
            if (expires == null) put(OfferField.Expiry, "Enter 1 to 30 days.")
            lengthProblem(message, OfferFormViewModel.MAX_MESSAGE)?.let { put(OfferField.Message, it) }
            lengthProblem(terms, OfferFormViewModel.MAX_MESSAGE)?.let { put(OfferField.TermsNote, it) }
        }
        val counter = if (problems.isNotEmpty() || amount == null) null else Counter(amount, message, terms, inspection, support, expires)
        return counter to problems
    }

    private fun days(text: String, range: IntRange): Int? =
        text.trim().takeIf { t -> t.isNotEmpty() && t.all { it in '0'..'9' } }?.toIntOrNull()?.takeIf { it in range }

    private companion object {
        const val OFFER = "offer"
        const val CHANGED = "This negotiation has changed. Go back and look at where it stands."
    }
}

/** The platform's minimum, and at least 14 days for a channel: Google makes a new owner wait 7 before the handover. */
fun shortestInspection(platformMinimum: Int, assetType: AssetType): Int =
    maxOf(platformMinimum, if (assetType == AssetType.SocialChannel) 14 else 1).coerceAtMost(CounterState.MAX_INSPECTION_DAYS)
