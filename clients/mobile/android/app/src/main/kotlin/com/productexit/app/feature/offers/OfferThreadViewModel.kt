package com.productexit.app.feature.offers

import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.listing.Confirmation
import com.productexit.app.feature.listing.Loader
import com.productexit.app.feature.listing.PersonalViewModel
import java.util.Locale
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** The buyer's negotiations, newest first. */
class OffersViewModel(api: OffersApi, person: Flow<String?>) : PersonalViewModel(person) {
    private val offers = Loader(::act) { api.mine() }
    val state: StateFlow<Loadable<List<OfferThread>>> = offers.state

    init {
        follow()
    }

    override fun reset(userId: String?) {
        offers.reset()
        if (userId != null) offers.load()
    }

    /** @param pulled the person pulled the list, or tapped Try again */
    fun refresh(pulled: Boolean = false) = offers.load(pulled)
}

/** What a buyer can do with their pending offer. */
enum class OfferAction { Accept, Decline, Withdraw }

/** @param working what is being done now */
data class AnswerState(
    val asking: OfferAction? = null,
    val working: OfferAction? = null,
    /** Nobody can tell whether this happened. Nothing can be done until that is known. */
    val unconfirmed: OfferAction? = null,
    /** What happened. */
    val result: String? = null,
    /** Why it didn't. */
    val notice: String? = null,
    val requirements: Requirements? = null,
    /** The deal that accepting opened, to show once. */
    val openedDeal: String? = null,
)

/** One negotiation: its history, and accepting, declining or withdrawing. */
class OfferThreadViewModel(
    /** The negotiation, or any proposal in it: a listing knows only the latest proposal. */
    private val offerId: String,
    private val api: OffersApi,
    /** Who pays Escrow.com's own fee, as the settings name it. */
    private val escrowFeePayer: suspend () -> String?,
    person: Flow<String?>,
    private val locale: Locale = Locale.getDefault(),
) : PersonalViewModel(person) {
    // A thread missing from the buyer's offers is no answer about it, so it stays null here.
    private val offers = Loader(::act) { api.mine().firstOrNull { it.has(offerId) } }

    /** The negotiation, or null when it isn't among their offers. */
    val thread: StateFlow<Loadable<OfferThread?>> = offers.state
    private val _answer = MutableStateFlow(AnswerState())
    val answer: StateFlow<AnswerState> = _answer.asStateFlow()
    private val _feeLine = MutableStateFlow<String?>(null)

    /** Who pays Escrow.com. The seller pays Product Exit's fee, at a rate that isn't known here, so it is never quoted. */
    val feeLine: StateFlow<String?> = _feeLine.asStateFlow()

    init {
        follow()
    }

    override fun reset(userId: String?) {
        offers.reset()
        _answer.value = AnswerState()
        if (userId == null) return
        offers.load()
        act {
            _feeLine.value = try { escrowFeeLine(escrowFeePayer()) } catch (_: ApiException) { null }
        }
    }

    fun refresh(pulled: Boolean = false) {
        // What an answer is checked against must not be overtaken.
        if (_answer.value.working == null) offers.load(pulled)
    }

    /** What can be done now, in the order the buttons go. Only the side the offer awaits can answer it. */
    fun actions(thread: OfferThread, answer: AnswerState): List<OfferAction> = when {
        thread.status != OfferStatus.Pending || answer.unconfirmed != null || answer.result != null -> emptyList()
        thread.awaiting == OfferSide.Buyer -> OfferAction.entries
        else -> listOf(OfferAction.Withdraw)
    }

    fun ask(action: OfferAction) = _answer.update {
        if (it.working != null || it.unconfirmed != null) it else AnswerState(asking = action)
    }

    fun dismiss() = _answer.update { it.copy(asking = null) }

    /** The person saw the notice about their deal. */
    fun dealShown() = _answer.update { it.copy(openedDeal = null) }

    fun confirmation(action: OfferAction, thread: OfferThread): Confirmation {
        val money = formatMoney(thread.amountCents, thread.currency, locale)
        val words = amountInWords(thread.amountCents, thread.currency, locale)
        return when (action) {
            OfferAction.Accept -> Confirmation(
                "Accept $money?", "A deal opens at $words. You and the seller then sign the agreements in the deal room.", "Accept $money",
            )
            OfferAction.Decline -> Confirmation(
                "Decline the seller's $money?", "You decline the seller's counter-offer of $words. This ends the negotiation.", "Decline",
            )
            OfferAction.Withdraw -> Confirmation(
                "Withdraw your offer?", "The offer on the table is $words. Withdrawing ends this negotiation, and the seller is told.", "Withdraw offer",
            )
        }
    }

    /**
     * Does what was asked, once.
     * @param shown the proposal the person said yes to. A newer one, read meanwhile, needs its own yes.
     */
    fun confirm(shown: OfferThread) {
        val now = _answer.value
        val action = now.asking ?: return
        if (now.working != null || action !in actions(shown, now)) return
        if (offers.value?.id != shown.id) {
            _answer.value = AnswerState(notice = CHANGED)
            return
        }
        _answer.value = AnswerState(working = action)
        act {
            try {
                val deal = when (action) {
                    OfferAction.Accept -> api.accept(shown.id)
                    OfferAction.Decline -> api.decline(shown.id).let { null }
                    OfferAction.Withdraw -> api.withdraw(shown.id).let { null }
                }
                done(action, shown, deal)
                offers.readNow()
            } catch (e: ApiException) {
                if (e.mayHaveWorked) {
                    check(action, shown)
                } else {
                    val requirements = Requirements.of(e)
                    _answer.value = AnswerState(requirements = requirements, notice = if (requirements == null) e.offerMessage() else null)
                    offers.readNow()
                }
            }
        }
    }

    fun checkAgain(shown: OfferThread) {
        val action = _answer.value.unconfirmed ?: return
        if (_answer.value.working != null) return
        _answer.update { it.copy(working = action) }
        act { check(action, shown) }
    }

    /**
     * An answer counts as given only when the server shows exactly what it would have done. Anything else means the
     * negotiation moved meanwhile.
     */
    private suspend fun check(action: OfferAction, shown: OfferThread) {
        val fresh = offers.readNow()
        if (fresh == null && offers.state.value.let { it !is Loadable.Loaded || it.refreshError != null }) {
            _answer.value = AnswerState(
                unconfirmed = action, notice = "We couldn't tell whether that went through. Check again before trying once more.",
            )
            return
        }
        val happened = when (action) {
            OfferAction.Accept -> fresh?.dealId != null && fresh.status == OfferStatus.Accepted
            OfferAction.Decline -> fresh?.status == OfferStatus.Declined
            OfferAction.Withdraw -> fresh?.status == OfferStatus.Withdrawn
        }
        when {
            happened -> done(action, shown, fresh?.dealId.takeIf { action == OfferAction.Accept })
            fresh?.id == shown.id && fresh.status == OfferStatus.Pending ->
                _answer.value = AnswerState(notice = "That didn't go through. You can try again.")
            else -> _answer.value = AnswerState(notice = CHANGED)
        }
    }

    private fun done(action: OfferAction, shown: OfferThread, dealId: String?) {
        val text = when (action) {
            OfferAction.Accept -> "You accepted ${formatMoney(shown.amountCents, shown.currency, locale)}. Your deal room is open."
            OfferAction.Decline -> "You declined the seller's counter-offer."
            OfferAction.Withdraw -> "You withdrew your offer."
        }
        _answer.value = AnswerState(result = text, openedDeal = dealId)
    }

    private companion object {
        const val CHANGED = "This negotiation has changed. Look at where it stands now."
    }
}

internal fun escrowFeeLine(payer: String?): String? = when (payer) {
    "buyer" -> "Escrow.com fee: paid by the buyer."
    "seller" -> "Escrow.com fee: paid by the seller."
    "split" -> "Escrow.com fee: split between buyer and seller."
    else -> null
}
