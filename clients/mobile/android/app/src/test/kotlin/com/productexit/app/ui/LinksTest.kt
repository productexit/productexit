package com.productexit.app.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The cases of the iPhone app's AppLinkTests, DeepLinkTests and PublicLinkTarget. */
class LinksTest {
    private val listing = "20000102-0000-4000-8000-000000000102"

    private fun opens(path: String, link: AppLink) = assertEquals(path, link, AppLink.parse(path))

    @Test
    fun `every link the server puts on a notification`() {
        opens("/listings/$listing", AppLink.Listing(ListingRef(listing)))
        opens("/listings/tallymatch-20000102?src=email", AppLink.Listing(ListingRef("tallymatch-20000102", src = "email")))
        opens("/messages/c1d2e3f4-0000-4000-8000-000000000001", AppLink.Thread("c1d2e3f4-0000-4000-8000-000000000001"))
        opens("/watchlist", AppLink.Saved(SavedPart.Watching))
        opens("/account/saved-searches", AppLink.Saved(SavedPart.Searches))
        opens("/account/invitations", AppLink.Saved(SavedPart.Invitations))
        opens("/account/buyer-profile", AppLink.BuyerProfile)
        opens("/studio/settings", AppLink.Account(AccountPage.Notifications))
        opens("/deals", AppLink.Offers)
        for (path in listOf(
            "/deals/$listing", "/studio/offers", "/studio/ndas", "/studio/listings/$listing?tab=analytics", "/pricing",
            "/account/team", "/account/billing", "/account/referrals", "/account/data",
        )) opens(path, AppLink.Website(path))
    }

    @Test
    fun `other pages of the website`() {
        opens("/me/offers", AppLink.Offers)
        opens("/messages", AppLink.Inbox)
        opens("/u/u2", AppLink.Profile("u2"))
        opens("/guides/valuing-saas", AppLink.Guide("valuing-saas"))
        opens("/sold", AppLink.Sold)
        opens("/sold/s1", AppLink.Sale("s1"))
        opens("/sold/stories/s1", AppLink.Story("s1"))
        opens("/help", AppLink.Account(AccountPage.Help))
        opens("/legal/acceptable-use", AppLink.Legal(LegalKind.AcceptableUse))
        opens("/legal/nonsense", AppLink.Website("/legal/nonsense"))
        opens("/account/security", AppLink.Account(AccountPage.Home))
        opens("/c/finance", AppLink.Website("/c/finance"))
        assertEquals("ab_C-1", (AppLink.parse("/verify-email?token=ab_C-1") as AppLink.VerifyEmail).token)
    }

    @Test
    fun `anything else opens Browse, never a blank screen`() {
        for (path in listOf(
            "", "/", "/listings", "/listings/not-a-listing", "/no-such-page", "/messages/a/b", "/verify-email",
            "https://evil.test/listings/$listing", "javascript:alert(1)", "listings/$listing", "//evil.test/x", "/u/..", "/a b",
        )) opens(path, AppLink.Home)
    }

    @Test
    fun `a listing's link keeps the share token's case and drops what is too long`() {
        val ref = ListingRef.parse("/listings/Tally-20000102/?share=AbC&src=${"x".repeat(41)}")!!
        assertEquals(ListingRef("tally-20000102", share = "AbC"), ref)
        assertEquals("20000102", ref.shortId)
        assertEquals("20000102", ListingRef.parse(listing)!!.shortId)
        assertNull(ListingRef.parse("tally20000102"))
        assertNull(ListingRef.parse("../me-20000102"))
    }

    @Test
    fun `the app takes only its own web links`() {
        val host = "productexit.com"
        assertEquals(AppLink.Profile("u2"), AppLink.fromWeb("https://productexit.com/u/u2", host))
        assertTrue(AppLink.fromWeb("https://ProductExit.com/verify-email?token=t", host) is AppLink.VerifyEmail)
        for (url in listOf(
            "http://productexit.com/u/u2", "https://evil.test/u/u2", "https://productexit.com:8443/u/u2",
            "https://a:b@productexit.com/u/u2", "https://productexit.com/verify-email", "https://productexit.com/u/",
            "https://productexit.com/pricing", "https://productexit.com",
        )) assertNull(url, AppLink.fromWeb(url, host))
    }

    @Test
    fun `links in text`() {
        fun target(url: String) = LinkTarget.parse(url, "productexit.com")
        assertEquals(LinkTarget.InApp(AppLink.Sold), target("/sold"))
        assertEquals(LinkTarget.InApp(AppLink.Sold), target("https://productexit.com/sold"))
        assertEquals(LinkTarget.External("https://example.com/a"), target("https://example.com/a"))
        assertEquals(LinkTarget.External("mailto:support@productexit.com"), target("mailto:support@productexit.com"))
        for (url in listOf("javascript:alert(1)", "https://u:p@example.com", "//evil.test", "intent://x", "sold", "file:///etc")) {
            assertNull(url, target(url))
        }
    }

    @Test
    fun `secrets are never printed, and purchase pages are known`() {
        assertFalse(AppLink.parse("/verify-email?token=secret").toString().contains("secret"))
        assertTrue(PurchasePages.contains("/pricing?x=1") && PurchasePages.contains("/studio/listings/new/a"))
        assertFalse(PurchasePages.contains("/pricing-guide") || PurchasePages.contains("/deals/1"))
    }
}
