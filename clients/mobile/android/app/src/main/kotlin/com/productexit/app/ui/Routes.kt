package com.productexit.app.ui

import kotlinx.serialization.Serializable

// Screens that other features open. A screen only its own feature opens has its route there.

// Tabs
@Serializable data object BrowseRoute
@Serializable data class SavedRoute(val part: SavedPart = SavedPart.Watching)
@Serializable data class InboxRoute(val activity: Boolean = false)
@Serializable data object OffersRoute

// feature/listing
/** @param ref an id, or a link's `<slug>-<short id>`. */
@Serializable data class ListingRoute(val ref: String, val share: String? = null, val src: String? = null)

// feature/browse
@Serializable data class CategoryRoute(val category: String)

// feature/offers
@Serializable data class OfferThreadRoute(val threadId: String)

// feature/inbox
@Serializable data class ThreadRoute(val conversationId: String)

// feature/blocks
@Serializable data object BlockedPeopleRoute

// feature/pages
@Serializable data class ProfileRoute(val userId: String)
@Serializable data object SoldRoute
@Serializable data class SaleRoute(val id: String)
@Serializable data class StoryRoute(val id: String)
@Serializable data object GuidesRoute
@Serializable data class GuideRoute(val slug: String)
@Serializable data object ValuationRoute
@Serializable data object NewsletterRoute

// feature/account
@Serializable data object AccountRoute
@Serializable data object EditProfileRoute
@Serializable data object BuyerProfileRoute
@Serializable data object ProofOfFundsRoute
@Serializable data object IdentityRoute
@Serializable data object NotificationSettingsRoute
@Serializable data object HelpRoute
@Serializable data class LegalRoute(val kind: LegalKind)

// feature/auth
@Serializable data object SignInRoute
@Serializable data object SignUpRoute
@Serializable data object ForgotPasswordRoute
