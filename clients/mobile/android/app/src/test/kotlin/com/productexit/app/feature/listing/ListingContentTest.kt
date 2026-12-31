package com.productexit.app.feature.listing

import com.productexit.app.feature.listing.ListingContent.Figure
import com.productexit.app.feature.listing.ListingContent.Offer
import java.time.Duration
import java.time.Instant
import java.util.Locale
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Ports the iPhone app's `ListingSectionsTests` and `MRRChartViewsTests`. */
class ListingContentTest {
    private fun page(name: String, now: Instant = captured, change: Json.() -> Unit = {}) =
        ListingContent(listing(name, change), now, Locale.US, denver)

    private fun ListingContent.badgeLabels() = badges.map { it.first }

    @Test
    fun `a listing with everything`() {
        val page = page("fixed-buyer")
        assertEquals("Briefwell", page.title)
        assertEquals("Legal", page.category)
        assertEquals(listOf("Post-revenue", "Verified revenue", "Code scan passed"), page.badgeLabels())
        assertEquals("Subscription billing · listed 7 days ago.", page.subtitle)
        assertTrue(page.isOthers)
        assertNotNull(page.traffic)
        assertNotNull(page.mrr)
        assertNotNull(page.tech)
        assertNotNull(page.code)
        assertNull(page.bids)
        assertNull(page.earlyAccess)
    }

    @Test
    fun `early access says when it opens`() {
        val page = page("early-pro")
        assertEquals(
            "Early access. This listing opens to everyone on December 23, 2026 at 9:29 AM. " +
                "Until then it's shown to Pro buyers and people the seller shares it with.",
            page.earlyAccess,
        )
        assertTrue("Early access" in page.badgeLabels())
        assertEquals(true, page.mrr?.canExport)
    }

    @Test
    fun `what the server masked is left out`() {
        val page = page("nda-anon")
        assertEquals("A software business in healthcare", page.title)
        assertEquals(listOf("Age"), page.metrics.figures.map(Figure::label))
        assertEquals("Verified by Stripe · last synced 1 day ago", page.metrics.verifiedBy?.text)
        assertNull(page.mrr)
        assertNull(page.traffic)
        assertTrue(page.images.isEmpty() && page.saas.isEmpty() && page.links.isEmpty() && page.socials.isEmpty())
        val nda = page.actions.nda!!
        assertEquals("Some details are confidential", nda.title)
        assertEquals(listOf("Product name, logo and links", "Revenue and costs"), nda.hidden)
        assertEquals(ListingContent.NdaAction.SignIn, nda.action)
    }

    @Test
    fun `an NDA can hide who the seller is`() {
        val hidden = page("nda-anon") {
            edit("seller") { put("displayName", "Confidential seller"); put("nameHidden", true) }
            edit("nda") { json("hidden", """["seller"]""") }
        }
        assertEquals(listOf("Seller's name and profile"), hidden.actions.nda?.hidden)
        assertFalse(hidden.seller.opensProfile)
        assertEquals("Name and reviews are shared once the seller approves your NDA.", hidden.seller.rating)
        assertTrue(page("nda-anon").seller.opensProfile) // servers without the field
    }

    @Test
    fun `the seller sees their own listing`() {
        val page = page("nda-seller")
        assertEquals("Formwell", page.title)
        assertFalse(page.isOthers)
        assertEquals(Offer.YourListing, page.actions.offer)
        assertEquals("NDA required", page.actions.nda?.title)
        assertEquals(ListingContent.NdaAction.ReviewSigned, page.actions.nda?.action)
        assertEquals(Figure("Monthly recurring revenue", "$4,800", false), page.metrics.figures.first())
        assertNull("one month is not a chart", page.mrr)
    }

    @Test
    fun `the NDA card follows the server`() {
        fun nda(json: String, viewer: String? = viewer(), status: String = "published") = page("nda-anon") {
            json("nda", json)
            if (viewer != null) json("viewer", viewer)
            put("status", status)
        }
        val unsigned = """{"kind":"builtin","hidden":["identity"],"unlocked":false,"status":"none"}"""
        assertEquals(ListingContent.NdaAction.Sign, nda(unsigned).actions.nda?.action)
        assertEquals(ListingContent.NdaAction.Sign, nda(unsigned, status = "under_offer").actions.nda?.action)
        assertNull("the server refuses it once the listing has ended", nda(unsigned, status = "ended").actions.nda?.action)

        val pending = nda("""{"kind":"custom","hidden":["financials","media","warp"],"unlocked":false,"status":"pending"}""")
        assertEquals("the identity isn't hidden, so the server's name stands", "Confidential listing", pending.title)
        assertEquals(listOf("Revenue and costs", "Photos and video"), pending.actions.nda?.hidden)
        assertTrue(pending.actions.nda!!.message.startsWith("The seller shares these after you sign their NDA"))
        assertEquals("You signed the NDA and we emailed you a copy. Priya N. is reviewing your request.", pending.actions.nda.standing)
        assertNull(pending.actions.nda.action)
        assertTrue(pending.actions.nda.hasSignedCopy)

        val approved = nda("""{"kind":"builtin","hidden":["identity","financials"],"unlocked":true,"status":"approved"}""")
        assertEquals("You're seeing confidential details covered by the NDA you signed. Keep them to yourself.", approved.actions.nda?.message)
        val declined = nda("""{"kind":"builtin","hidden":["identity"],"unlocked":false,"status":"declined"}""")
        assertEquals("The seller decided not to share these details with you.", declined.actions.nda?.standing)
    }

    @Test
    fun `the price is exact, with an approximation beside it`() {
        val price = page("fixed-buyer").price
        assertEquals("Asking price", price.label)
        assertEquals("$132,000", price.amount)
        assertEquals("≈ €123,283.83", price.approximate)
        assertEquals("≈ 2.5× annualized revenue", price.multiple)
        assertNull(price.auctionStatus(captured))
        assertNull(page("fixed-buyer") { put("displayCurrency", "USD") }.price.approximate)
    }

    @Test
    fun `an auction shows its bid, and one countdown`() {
        val bidder = page("auction-anon")
        assertEquals("Current bid", bidder.price.label)
        assertEquals("$56,000", bidder.price.amount)
        assertEquals("3 bids · Reserve not met", bidder.price.auctionStatus(captured))
        assertNull(bidder.price.ends(captured))
        assertEquals(Offer.Bidding("Minimum bid $57,120", null), bidder.actions.offer)

        val seller = page("auction-anon") { json("viewer", """{"isSeller":true,"watching":false,"productId":"p1"}""") }
        assertEquals("3 bids · 1d 23h left · Reserve not met", seller.price.auctionStatus(captured))
        assertEquals("3 bids, 1 day 23 hours left, Reserve not met", seller.price.auctionStatus(captured, spoken = true))
        assertEquals("Ends December 23, 2026 at 9:24 AM", seller.price.ends(captured))
        assertNull(seller.price.ends(captured + Duration.ofDays(3)))

        val leading = page("auction-anon") { edit("auction") { put("viewerStatus", "leading") } }
        assertEquals(Offer.Bidding("Minimum bid $57,120", "You're the highest bidder."), leading.actions.offer)
    }

    @Test
    fun `the server decides when bidding ends, not this phone's clock`() {
        assertTrue(page("auction-anon", captured + Duration.ofDays(3)).actions.offer is Offer.Bidding)
        val closed = page("auction-anon") { edit("auction") { put("open", false) } }
        assertFalse(closed.isLive)
        assertEquals(Offer.Closed("This auction has ended."), closed.actions.offer)
        val won = page("auction-anon") { edit("auction") { put("open", false); put("viewerStatus", "leading") } }
        assertEquals(Offer.Closed("This auction has ended. Your bid was the highest."), won.actions.offer)
        assertFalse(page("auction-anon") { put("status", "under_offer") }.isLive)
    }

    @Test
    fun `bid history names the visitor you`() {
        val bids = page("auction-anon") {
            edit("auction") { set("bids", JsonArray(items("bids").mapIndexed { i, bid -> if (i == 0) bid.changed { put("isViewer", true) } else bid })) }
        }.bids!!
        assertEquals(listOf("You", "Bidder 2", "Bidder 1"), bids.rows.map { it.bidder })
        assertEquals("1 day ago", bids.rows.first().whenPlaced)
        assertEquals("$56,000", bids.rows.first().amount)
    }

    @Test
    fun `what can be done follows the server`() {
        fun offer(name: String, change: Json.() -> Unit = {}) = page(name, change = change).actions.offer
        assertEquals(Offer.Closed("Under offer. A deal is in progress."), offer("underoffer-anon"))
        assertEquals(Offer.Closed("Under LOI. The seller is in exclusive talks."), offer("underoffer-anon") { put("underLoi", true) })
        assertEquals(Offer.Open, offer("fixed-buyer"))
        // Sold, withdrawn and removed, as a watched one can be, and a status this version doesn't know.
        for (status in listOf("ended", "sold", "withdrawn", "removed", "relisting")) {
            assertEquals(status, Offer.Closed("This listing isn't taking offers."), offer("fixed-buyer") { put("status", status) })
        }
        assertEquals(Offer.YourDeal("d1"), offer("underoffer-anon") { json("viewer", viewer(dealId = "d1")) })
        assertEquals(
            Offer.Pending("o1", "Your offer of $120,000 is with the seller.", theirMove = false),
            offer("fixed-buyer") { json("viewer", viewer(pendingOffer("o1", 12_000_000, "seller"))) },
        )
        assertEquals(
            Offer.Pending("o2", "The seller replied with $125,000. It's your turn to answer.", theirMove = true),
            offer("fixed-buyer") { json("viewer", viewer(pendingOffer("o2", 12_500_000, "buyer"))) },
        )
    }

    @Test
    fun `buyer requirements are for buyers only`() {
        val required = """{"requireIdentity":true,"requireProofOfFunds":true,"proofTier":"50k_250k"}"""
        assertEquals(
            listOf("Verified identity", "Proof of funds ($50k–$250k or above)"),
            page("fixed-buyer") { json("buyerRequirements", required) }.actions.requirements,
        )
        assertTrue(page("nda-seller") { json("buyerRequirements", required) }.actions.requirements.isEmpty())
        assertTrue(page("fixed-buyer") { json("buyerRequirements", """{"requireIdentity":false,"requireProofOfFunds":false,"proofTier":""}""") }.actions.requirements.isEmpty())
    }

    @Test
    fun `figures say what is verified`() {
        val metrics = page("fixed-buyer").metrics
        assertEquals(
            listOf("Monthly recurring revenue", "Trailing 12-mo revenue", "Paying customers", "Monthly churn", "Monthly costs", "Net revenue retention", "Age"),
            metrics.figures.map(Figure::label),
        )
        assertEquals(listOf("$4,400", "$49,489.07", "63", "1.2%", "$96", "101%", "44 mo"), metrics.figures.map(Figure::value))
        assertEquals(listOf("Monthly costs"), metrics.figures.filter(Figure::selfReported).map(Figure::label))
        assertEquals(ListingContent.Source("Verified by Stripe · last synced 7 h ago", true), metrics.verifiedBy)

        val unverified = page("fixed-buyer") { json("verifications", "[]") }.metrics
        assertEquals(6, unverified.figures.count(Figure::selfReported))
        assertNull(unverified.verifiedBy)
    }

    @Test
    fun `before revenue the traction is shown`() {
        val page = page("prerevenue-anon")
        assertEquals(listOf("Waitlist", "Stars", "Monthly costs", "Age"), page.metrics.figures.map(Figure::label))
        assertTrue(page.metrics.figures.all { it.selfReported || it.label == "Age" })
        assertNull(page.mrr)
    }

    @Test
    fun `a channel's revenue is never verified and never MRR`() {
        val page = page("fixed-buyer") {
            put("assetType", "social_channel")
            put("domainUnverified", true)
            json(
                "channel",
                """{"channelUrl":"https://www.youtube.com/@brief","niche":"Law","subscribers":120000,"monthlyViews":900000,"monetized":true,
                    "brandAccount":false,"activeStrikes":0,"contentNotes":" ","monthlyRevenueCents":250000,"monthlyProfitCents":200000,
                    "revenueReviewedAt":"2026-12-01T12:00:00Z"}""",
            )
        }
        assertEquals("YouTube channel", page.type)
        assertEquals(listOf("Subscribers", "Monthly views", "Monthly revenue", "Monthly profit", "Age"), page.metrics.figures.map(Figure::label))
        assertTrue(page.metrics.figures.filter { it.label != "Age" }.all(Figure::selfReported))
        assertNull(page.metrics.verifiedBy)
        assertNull(page.price.multiple)
        assertNull(page.mrr)
        assertNull(page.tech)
        assertNull(page.code)
        assertTrue(page.saas.isEmpty())
        assertEquals(listOf("Post-revenue"), page.badgeLabels())
        assertFalse(page.checks.any { it.title.startsWith("Revenue") })
        assertEquals("Listed 7 days ago.", page.subtitle)
        assertEquals("Figures are provided by the seller. Do your own due diligence.", page.disclaimer)
        val channel = page.channel!!
        assertEquals("Revenue reviewed by our team on December 1, 2026", channel.review)
        assertEquals("www.youtube.com", channel.link?.host)
        assertNull(channel.contentNotes)
        assertTrue(channel.transfer.startsWith("This channel isn't on a Brand Account yet"))
        val elsewhere = page("fixed-buyer") {
            put("assetType", "social_channel")
            json("channel", """{"channelUrl":"https://youtube.com.evil.example/x"}""")
        }
        assertNull(elsewhere.channel?.link)
    }

    @Test
    fun `an NDA hides a channel's name behind its kind`() {
        val page = page("nda-anon") { put("assetType", "social_channel") }
        assertEquals("A YouTube channel in healthcare", page.title)
    }

    @Test
    fun `SaaS metrics carry their source`() {
        val figures = page("fixed-buyer").saas
        assertEquals(
            listOf("MRR growth, 3 months", "MRR growth, 6 months", "Gross MRR churn", "Net revenue retention", "ARPU", "Annual profit", "Profit margin"),
            figures.map { it.label },
        )
        assertEquals(listOf("1.2%", "1.2%", "1.2%", "101%", "$69.84", "$48,337.07", "97.7%"), figures.map { it.value })
        assertEquals(listOf("Verified", "Verified", "Self-reported", "Self-reported", "Verified", "Partial", "Partial"), figures.map { it.source })
    }

    @Test
    fun `traffic is newest first, with the month still going marked`() {
        val traffic = page("fixed-buyer").traffic!!
        assertEquals("Verified by Plausible · synced 2 h ago", traffic.verifiedBy.text)
        assertEquals(listOf("December 2026 (so far)", "November 2026", "October 2026", "September 2026"), traffic.months.map { it.label })
        assertEquals(listOf("Visitors, November 2026", "Pageviews, November 2026", "Visitors, last 4 months"), traffic.facts.map(Figure::label))
        assertEquals(listOf("4,150", "11,400", "16,900"), traffic.facts.map(Figure::value))
        assertEquals(1f, traffic.months.last().share)
    }

    @Test
    fun `the MRR chart says where it went and what is verified`() {
        val chart = page("fixed-buyer").mrr!!
        val mrr = chart.views.first()
        assertEquals("MRR, last 12 months", chart.title)
        assertEquals("Verified by Stripe · synced 7 h ago", chart.source.text)
        assertEquals("Jan", mrr.months.first().label)
        assertEquals("January 2026, $3,858.93, verified", mrr.months.first().spoken)
        assertEquals("From $3,858.93 in January 2026 to $4,400 in December 2026, up 14%.", mrr.summary)
        assertEquals("Every month is verified by the connected source.", chart.verifiedMonths)
        assertEquals(
            listOf("Stripe: MRR is rebuilt from subscriptions as they are now, so past plan changes are not reflected in earlier months."),
            chart.caveats,
        )
        assertEquals(listOf("$4K", "$0", "$1.25M", "-$300"), listOf(400_000L, 0L, 125_000_000L, -30_000L).map(chart::axisLabel))
        assertFalse(chart.canExport)
    }

    @Test
    fun `mixed months name the verified ones`() {
        val chart = page("fixed-buyer") {
            set("mrrHistory", JsonArray(items("mrrHistory").mapIndexed { i, m -> if (i < 3 || i == 6) m.changed { put("verified", false) } else m }))
        }.mrr!!
        assertEquals(
            "Verified by the connected source: April 2026 to June 2026 and August 2026 to December 2026. " +
                "The other months are self-reported, and drawn lighter.",
            chart.verifiedMonths,
        )
        assertTrue(chart.views.first().months.first().faded)
    }

    private fun chart(movementMonths: Int, change: Json.() -> Unit = {}) = page("fixed-buyer") {
        val history = items("mrrHistory")
        set(
            "mrrHistory",
            JsonArray(
                history.mapIndexed { i, m ->
                    if (i < history.size - movementMonths) m else m.changed {
                        put("newMrrCents", 20_000)
                        put("expansionMrrCents", 5_000)
                        put("contractionMrrCents", 1_000)
                        putNull("churnedMrrCents")
                    }
                },
            ),
        )
        change()
    }.mrr!!

    @Test
    fun `which charts are offered`() {
        fun labels(chart: MrrChart) = chart.views.map { it.label }
        assertEquals(listOf("MRR", "Revenue, costs and profit"), labels(chart(1)))
        assertEquals(listOf("MRR", "MRR movement", "Revenue, costs and profit"), labels(chart(2)))
        assertEquals(listOf("MRR"), labels(chart(0) { edit("metrics") { putNull("monthlyCostsCents") } }))
        val noRevenue = chart(0) { set("mrrHistory", JsonArray(items("mrrHistory").map { m -> m.changed { put("revenueCents", 0) } })) }
        assertEquals(listOf("MRR"), labels(noRevenue))
    }

    @Test
    fun `movement goes up and down, in words for each month`() {
        val movement = chart(2).views[1]
        assertEquals("November 2026: new +$200, expansion +$50, contraction -$10, churned n/a", movement.months[0].spoken)
        assertEquals(listOf(20_000L, 5_000L, -1_000L, null), movement.months[0].values)
        assertEquals("Over 2 months: $400 new, $100 expansion, $20 contraction and $0 churned MRR.", movement.summary)
    }

    @Test
    fun `profit is revenue less the stated costs`() {
        val profit = chart(0).views[1]
        assertEquals("December 2026: revenue $4,400, costs $96, profit $4,304", profit.months.last().spoken)
        assertEquals(
            "Revenue went from $3,858.93 in January 2026 to $4,400 in December 2026. Costs are $96 a month, leaving $4,304 profit in December 2026.",
            profit.summary,
        )
    }

    @Test
    fun `long text is cut after six sentences`() {
        val long = (1..8).joinToString(" ") { "Sentence $it is here." }
        assertEquals((1..6).joinToString(" ") { "Sentence $it is here." }, firstSentences(long, 6))
        assertNull(firstSentences("One. Two.", 6))
        assertEquals("Version 1.2 is out.", firstSentences("Version 1.2 is out. Really!", 1))
    }

    @Test
    fun `links are web pages only, and the video opens only on its provider`() {
        val page = page("fixed-buyer") {
            json("links", """[{"label":"Docs","url":"https://briefwell.com/docs"},{"label":"Call","url":"tel:123"},{"label":"Bad","url":"javascript:alert(1)"}]""")
            json("socials", """[{"platform":"x","url":"https://x.com/briefwell"},{"platform":"myspace","url":"https://myspace.com/b"}]""")
        }
        assertEquals(listOf("Docs"), page.links.map { it.label })
        assertEquals("briefwell.com", page.links.first().host)
        assertEquals(listOf("X"), page.socials.map { it.label })
        assertEquals("Watch on YouTube", page.video?.title)
        assertNull(page("fixed-buyer") { json("video", """{"provider":"youtube","url":"https://evil.example/watch"}""") }.video)
    }

    @Test
    fun `tech, code, terms, checks and the seller`() {
        val page = page("fixed-buyer")
        val tech = page.tech!!
        assertEquals("3,970 commits · 52% test coverage · code scan passed", tech.summary)
        assertEquals(listOf("PHP 64%", "Vue 23%", "Blade 9%", "Other 4%"), tech.languages.map { "${it.name} ${it.share}" })
        assertEquals("$48", tech.services.first().cost)
        assertEquals("% of volume", tech.services.last().cost)
        assertEquals(listOf("41", "130", "December 20, 2026", "3", "2.4 years", "12", "~2,250", "Yes"), page.code!!.facts.map(Figure::value))
        assertEquals("Go 66.7% · TypeScript 33.3%", page.code.languages)
        assertTrue("your 7-day inspection window ends" in page.terms.escrow)
        assertEquals(
            "Handover contract: 30 days of support and a 36-month non-compete. You and the seller both sign it when an offer is accepted.",
            page.terms.handover,
        )
        assertEquals(listOf("Revenue verified", "Traffic verified", "Code scan passed", "Seller identity verified"), page.checks.map { it.title })
        assertEquals("Backend engineer · member since 2026", page.seller.subtitle)
        assertEquals("No reviews yet", page.seller.rating)
        // As the website's toFixed(1), on the exact value: 4.25 is a tie, 4.35 is held as 4.3499….
        for ((average, text) in listOf(4.25 to "4.3 (1 review)", 4.35 to "4.3 (1 review)", 5.0 to "5.0 (1 review)")) {
            assertEquals(text, page("fixed-buyer") { edit("seller") { put("ratingAverage", average); put("ratingCount", 1) } }.seller.rating)
        }
    }

    @Test
    fun `a product without recurring billing says so`() {
        assertEquals("Free, no billing · listed 7 days ago.", page("fixed-buyer") { put("billingModel", "none") }.subtitle)
        assertEquals("One-time purchase · listed 7 days ago.", page("fixed-buyer") { put("billingModel", "one_time") }.subtitle)
    }

    @Test
    fun `values this version doesn't know still open the page`() {
        val page = page("fixed-buyer") {
            put("status", "paused")
            put("billingModel", "barter")
            put("plan", "gold")
            put("assetType", "robot")
            json("video", """{"provider":"tiktok","url":"https://tiktok.com/x"}""")
            put("extra", 1)
        }
        assertEquals("Listed 7 days ago.", page.subtitle)
        assertNull(page.video)
        assertNull(page.type)
    }
}
