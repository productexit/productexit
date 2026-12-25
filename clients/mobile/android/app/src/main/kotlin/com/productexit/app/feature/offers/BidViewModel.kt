package com.productexit.app.feature.offers

import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.timeLeft
import com.productexit.app.feature.listing.BidStanding
import com.productexit.app.feature.listing.Confirmation
import com.productexit.app.feature.listing.Draft
import com.productexit.app.feature.listing.ListingDetail
import com.productexit.app.feature.listing.Loader
import com.productexit.app.feature.listing.PersonalViewModel
import com.productexit.app.feature.listing.followAuction
import com.productexit.app.feature.listing.takesBids
import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import java.util.Locale
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class BidState(
    /** Whole units of the listing's currency. Empty bids the minimum. */
    val amountText: String = "",
    val acknowledged: Boolean = false,
    val amountProblem: String? = null,
    val acknowledgementProblem: String? = null,
    /** Why the bid was refused, or that nobody knows yet whether it went through. */
    val notice: String? = null,
    val requirements: Requirements? = null,
    /** What came of the last bid, once the listing was read again. */
    val result: String? = null,
    val confirming: Confirmation? = null,
    val placing: Boolean = false,
) {
    fun cleared() = BidState(amountText = amountText, acknowledged = acknowledged)
}

/** A live auction at one moment, in words. The minimum is the server's, never worked out here. */
class AuctionView(listing: ListingDetail, now: Instant, locale: Locale = Locale.getDefault(), zone: ZoneId = ZoneId.systemDefault()) {
    private val auction = listing.auction
    private val endsAt = auction?.endsAt

    /** Taking bids: open on the server, and before its end by this phone's clock. */
    val isLive: Boolean = listing.takesBids && endsAt != null && endsAt > now

    /** Past its end by this phone's clock while the server still takes bids: a late bid may have moved the end on. */
    private val isClosing = listing.takesBids && endsAt != null && endsAt <= now
    val current: String = formatMoney(auction?.let { it.currentBidCents ?: it.startingBidCents } ?: 0, listing.currency, locale)
    val currentLabel: String = if (auction?.currentBidCents == null) "Starting bid" else "Current bid"
    val minimum: String = "Minimum bid ${formatMoney(auction?.minNextBidCents ?: 0, listing.currency, locale)}"

    /** "57,120", in the empty field. */
    val placeholder: String = AmountText.wholeUnits(auction?.minNextBidCents ?: 0, listing.currency, locale)

    /** "4h 12m", and the seconds in the last hour. Null when bids aren't taken. */
    val clock: String? = if (isLive) clockText(Duration.between(now, endsAt)) else null
    val spokenClock: String? = if (isLive) endsAt?.let { timeLeft(it, now, spoken = true) } else null
    val ends: String? = if (isLive) endsAt?.let { "Ends ${DateWords(locale, zone).dateTime(it)}" } else null
    val endedText: String = if (isClosing) "This auction is closing." else ENDED
    val leading: Boolean = auction?.viewerStatus == BidStanding.Leading
    val standing: String? = when (auction?.viewerStatus) {
        BidStanding.Leading -> if (isLive) "You're the highest bidder." else "Your bid was the highest."
        BidStanding.Outbid -> if (isLive) "You've been outbid." else null
        else -> null
    }

    companion object {
        const val ENDED = "This auction has ended."

        fun clockText(left: Duration): String = when {
            left.toDays() > 0 -> "${left.toDays()}d ${left.toHours() % 24}h"
            left.toHours() > 0 -> "${left.toHours()}h ${left.toMinutes() % 60}m"
            else -> "${left.toMinutes()}m ${left.seconds % 60}s"
        }
    }
}

/** Bidding on a live auction. What it says of a bid comes from the listing, read again after it was sent. */
class BidViewModel(
    /** Reads the listing, without counting a visit. */
    private val load: suspend () -> ListingDetail,
    private val place: suspend (listingId: String, amountCents: Long, currency: String) -> Unit,
    person: Flow<String?>,
    draft: Draft,
    private val now: () -> Instant = Instant::now,
    private val locale: Locale = Locale.getDefault(),
    private val zone: ZoneId = ZoneId.systemDefault(),
) : PersonalViewModel(person, draft) {
    private val typed = draft
    private val listing = Loader(::act) { load() }
    val page: StateFlow<Loadable<ListingDetail>> = listing.state
    private val _state = MutableStateFlow(BidState())
    val state: StateFlow<BidState> = _state.asStateFlow()

    /** The amount they were asked about: what is sent, whatever the field or the minimum says by then. */
    private var asked: Long? = null

    /** A bid whose answer was lost, and that the listing hasn't shown yet. */
    private var unconfirmed: Lost? = null

    private class Lost(val cents: Long, val endedAt: Instant?)

    init {
        follow()
    }

    override fun reset(userId: String?) {
        unconfirmed = null
        asked = null
        _state.value = BidState(amountText = typed[AMOUNT].orEmpty())
        listing.reset()
        if (userId != null) refresh()
    }

    /** @param pulled the person asked for it */
    fun refresh(pulled: Boolean = false) {
        if (pulled) listing.refreshing()
        act { read() }
    }

    /** Runs while the page is on screen. */
    suspend fun followClock() = followAuction({ listing.value }, now) { read() }

    /** A read that works is the answer to a bid whose own was lost, when it was asked for after that bid. */
    private suspend fun read(): ListingDetail? {
        val open = unconfirmed
        val fresh = listing.readNow() ?: return null
        if (open != null && open === unconfirmed) {
            unconfirmed = null
            settle(open, fresh)
        }
        return fresh
    }

    fun view(listing: ListingDetail, at: Instant) = AuctionView(listing, at, locale, zone)

    fun setAmount(text: String) {
        typed[AMOUNT] = text
        _state.update { it.copy(amountText = text, amountProblem = null) }
    }

    fun setAcknowledged(on: Boolean) = _state.update { it.copy(acknowledged = on, acknowledgementProblem = null) }

    /** Marks what is wrong, or asks for a yes. */
    fun review() {
        val shown = listing.value ?: return
        val auction = shown.auction ?: return
        if (_state.value.placing) return
        _state.update { it.cleared() }
        if (!view(shown, now()).isLive) return _state.update { it.copy(notice = AuctionView.ENDED) }
        val text = _state.value.amountText
        val minimum = auction.minNextBidCents
        val cents = if (text.isBlank()) minimum else AmountText.wholeCents(text, shown.currency, locale)
        val problem = when {
            cents == null -> "Enter a whole amount, like ${AmountText.wholeUnits(minimum, shown.currency, locale)}."
            cents < minimum -> "Bids must be at least ${money(minimum, shown)}."
            else -> null
        }
        when {
            problem != null || cents == null -> _state.update { it.copy(amountProblem = problem) }
            !_state.value.acknowledged -> _state.update { it.copy(acknowledgementProblem = "Tick the box to confirm before bidding.") }
            else -> {
                asked = cents
                _state.update { it.copy(confirming = Confirmation("Place a bid of ${money(cents, shown)}?", NOTES, "Place bid")) }
            }
        }
    }

    fun dismissConfirmation() {
        asked = null
        _state.update { it.copy(confirming = null) }
    }

    /** Sends the bid they said yes to, once. */
    fun confirm() {
        val cents = asked ?: return
        val shown = listing.value ?: return
        asked = null
        _state.update { it.cleared() }
        if (_state.value.placing) return
        if (!view(shown, now()).isLive) return _state.update { it.copy(notice = AuctionView.ENDED) }
        unconfirmed = null
        _state.update { it.copy(placing = true) }
        act {
            send(cents, shown)
            _state.update { it.copy(placing = false) }
        }
    }

    private suspend fun send(cents: Long, shown: ListingDetail) {
        val bid = Lost(cents, shown.auction?.endsAt)
        val amount = money(cents, shown)
        try {
            place(shown.id, cents, shown.currency)
        } catch (e: ApiException) {
            val fresh = read()
            val landed = e.code == BID_TOO_LOW && fresh != null && fresh.hasBid(cents)
            val requirements = Requirements.of(e)
            when {
                // A second try of a bid that had arrived.
                landed -> arrived(
                    "Your bid of $amount was already placed. " +
                        if (fresh.auction?.viewerStatus == BidStanding.Leading) "It's the highest." else "Someone has since bid more.",
                )
                e.mayHaveWorked && fresh != null -> settle(bid, fresh)
                e.mayHaveWorked -> {
                    unconfirmed = bid
                    _state.update {
                        it.copy(notice = "We couldn't tell whether your bid of $amount went through. We'll check when the connection is back.")
                    }
                }
                requirements != null -> _state.update { it.copy(requirements = requirements) }
                e.code in setOf(BID_TOO_LOW, "CURRENCY_MISMATCH", ErrorCode.VALIDATION_FAILED) ->
                    _state.update { it.copy(amountProblem = e.offerMessage()) }
                else -> _state.update { it.copy(notice = e.offerMessage()) }
            }
            return
        }
        arrived(placed(bid, read() ?: shown))
    }

    private fun settle(bid: Lost, fresh: ListingDetail) {
        if (fresh.hasBid(bid.cents)) arrived(placed(bid, fresh))
        else _state.update { it.copy(notice = "Your bid of ${money(bid.cents, fresh)} didn't go through. Try again.") }
    }

    private fun arrived(result: String) {
        typed[AMOUNT] = ""
        _state.update { it.copy(result = result, amountText = "", notice = null, amountProblem = null) }
    }

    private fun placed(bid: Lost, fresh: ListingDetail): String {
        val amount = money(bid.cents, fresh)
        val end = fresh.auction?.endsAt
        return (
            if (fresh.auction?.viewerStatus == BidStanding.Outbid) "Your bid of $amount was placed, but someone has since bid more."
            else "Your bid of $amount is the highest."
            ) + if (end != null && bid.endedAt != null && end > bid.endedAt) " The auction now ends ${DateWords(locale, zone).dateTime(end)}." else ""
    }

    private fun ListingDetail.hasBid(cents: Long) = auction?.bids?.any { it.isViewer && it.amountCents == cents } == true

    private fun money(cents: Long, listing: ListingDetail) = formatMoney(cents, listing.currency, locale)

    companion object {
        /** Under the button, and asked with every bid. */
        const val NOTES = "Bids are binding. A bid in the last 10 minutes extends the auction so everyone can respond."
        private const val BID_TOO_LOW = "BID_TOO_LOW"
        private const val AMOUNT = "bid"
    }
}
