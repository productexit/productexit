package com.productexit.app.ui

import androidx.annotation.Keep
import java.net.URI
import java.net.URISyntaxException
import java.net.URLDecoder

/** A listing as a link names it: its id, or `<slug>-<first 8 hex digits of the id>`. */
data class ListingRef(
    /** What goes in `/api/v1/listings/{ref}`. */
    val ref: String,
    /** The seller's share token, which opens the listing before its public date. Sent with every load. */
    val share: String? = null,
    /** Where the link came from, such as `email`. Sent with the visit that counts. */
    val src: String? = null,
) {
    /** The first eight hex digits of the listing's id. */
    val shortId: String get() = if (UUID_PATTERN.matches(ref)) ref.take(8) else ref.takeLast(8)

    companion object {
        private val UUID_PATTERN = Regex("[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")
        private val SLUG_PATTERN = Regex("([a-z0-9-]*-)?[0-9a-f]{8}")

        /** Null for anything that can't name a listing. */
        fun parse(idOrPath: String): ListingRef? {
            val whole = idOrPath.trim()
            val ref = whole.lowercase().substringBefore('?').substringBefore('#').removePrefix("/listings/").removeSuffix("/")
            if (ref.length > 200 || !(UUID_PATTERN.matches(ref) || SLUG_PATTERN.matches(ref))) return null
            // The query keeps its case: a token is case-sensitive.
            val query = queryOf(whole.substringAfter('?', "").substringBefore('#'))
            return ListingRef(
                ref,
                share = query["share"]?.takeIf { it.length in 1..100 }, // the server's limits
                src = query["src"]?.takeIf { it.length in 1..40 },
            )
        }
    }
}

/** Route arguments find their enum by name, so R8 must leave these alone. */
@Keep
enum class LegalKind(val wire: String, val slug: String) {
    Terms("terms", "terms"),
    Privacy("privacy", "privacy"),
    Fees("fees", "fees"),
    Cookies("cookies", "cookies"),
    AcceptableUse("acceptable_use", "acceptable-use"),
}

@Keep
enum class SavedPart { Watching, Searches, Invitations }

enum class AccountPage { Home, Profile, Notifications, Help }

/** Where a path on the website opens in the app. The one map for notification links, App Links and links on public pages. */
sealed interface AppLink {
    /** Browse. For anything the app can't make sense of, so a link never opens a blank screen. */
    data object Home : AppLink
    data class Listing(val ref: ListingRef) : AppLink
    data class Thread(val id: String) : AppLink
    data object Inbox : AppLink
    data object Offers : AppLink
    data class Saved(val part: SavedPart) : AppLink
    data object BuyerProfile : AppLink
    data class Account(val page: AccountPage) : AppLink
    data class Legal(val kind: LegalKind) : AppLink
    data class Profile(val userId: String) : AppLink
    data object Sold : AppLink
    data class Sale(val id: String) : AppLink
    data class Story(val id: String) : AppLink
    data object Guides : AppLink
    data class Guide(val slug: String) : AppLink
    data object Valuation : AppLink
    data object Newsletter : AppLink

    /** Confirms an email address. Not a data class: the token is a secret. */
    class VerifyEmail(val token: String) : AppLink {
        override fun toString() = "VerifyEmail"
    }

    /** A page of the website the app doesn't have, with its query: a notice says where it is. */
    data class Website(val path: String) : AppLink

    companion object {
        /** First segments of website pages the app doesn't have. */
        private val websitePages =
            setOf("studio", "deals", "pricing", "account", "billing", "legal", "c", "team", "admin", "github")

        /** @param path relative to the site, as notifications have them, such as `/listings/<id>?src=email`. */
        fun parse(path: String): AppLink {
            if (!path.startsWith("/") || path.startsWith("//")) return Home
            val uri = uriOf(path) ?: return Home
            val segments = uri.rawPath.orEmpty().split('/').filter { it.isNotEmpty() }.map(::decode)
            if (segments.any { it == ".." || it == "." }) return Home
            val withQuery = uri.rawPath + (uri.rawQuery?.let { "?$it" } ?: "")
            val first = segments.firstOrNull() ?: return Home
            val second = segments.getOrNull(1)
            when (segments.size) {
                1 -> when (first) {
                    "sold" -> return Sold
                    "guides" -> return Guides
                    "valuation" -> return Valuation
                    "newsletter" -> return Newsletter
                    "messages" -> return Inbox
                    "deals", "offers" -> return Offers
                    "watchlist" -> return Saved(SavedPart.Watching)
                    "account" -> return Account(AccountPage.Home)
                    "profile" -> return Account(AccountPage.Profile)
                    "help" -> return Account(AccountPage.Help)
                    "verify-email" ->
                        return queryOf(uri.rawQuery.orEmpty())["token"]?.takeIf { it.isNotEmpty() }?.let(::VerifyEmail) ?: Home
                }
                2 -> when (first) {
                    "sold" -> if (second != "stories") return Sale(second!!)
                    "guides" -> return Guide(second!!)
                    "u" -> return Profile(second!!)
                    "listings" -> return ListingRef.parse(withQuery)?.let(::Listing) ?: Home
                    "messages" -> return Thread(second!!)
                    "legal" -> LegalKind.entries.firstOrNull { it.slug == second }?.let { return Legal(it) }
                }
                3 -> if (first == "sold" && second == "stories") return Story(segments[2])
            }
            return when (segments.joinToString("/")) {
                "me/offers" -> Offers
                "account/saved-searches" -> Saved(SavedPart.Searches)
                "account/invitations" -> Saved(SavedPart.Invitations)
                "account/buyer-profile" -> BuyerProfile
                "account/security" -> Account(AccountPage.Home) // password and two-factor are there
                "studio/settings" -> Account(AccountPage.Notifications) // the website keeps email settings in Studio
                else -> if (first in websitePages) Website(withQuery) else Home
            }
        }

        /**
         * A link Android gives the app. Null for anything the website should handle. The manifest and
         * `assetlinks.json` in `clients/web` must claim the same ones.
         * @param host the website's, which is also the API's.
         */
        fun fromWeb(url: String, host: String): AppLink? {
            val path = pathOn(url, host) ?: return null
            val claimed = path.substringBefore('?').let { it == "/verify-email" || it == "/verify-email/" } ||
                listOf("/listings/", "/u/", "/messages/").any { path.startsWith(it) && path.substringBefore('?').length > it.length }
            if (!claimed) return null
            val link = parse(path)
            return if (path.startsWith("/verify-email")) link as? VerifyEmail else link
        }

        private fun pathOn(url: String, host: String): String? {
            val uri = uriOf(url) ?: return null
            if (!uri.scheme.equals("https", ignoreCase = true) || !uri.host.equals(host, ignoreCase = true)) return null
            if (uri.userInfo != null || uri.port !in setOf(-1, 443)) return null
            return uri.rawPath.ifEmpty { "/" } + (uri.rawQuery?.let { "?$it" } ?: "")
        }
    }
}

/** Where a link in text the app shows (a guide, a legal document, a message) goes. */
sealed interface LinkTarget {
    data class InApp(val link: AppLink) : LinkTarget

    /** Another site, or an email address. */
    data class External(val url: String) : LinkTarget

    companion object {
        /** Null for a link that must not be followed, such as a script or an address with a password. */
        fun parse(url: String, host: String): LinkTarget? {
            val uri = uriOf(url) ?: return null
            if (uri.userInfo != null) return null
            return when (uri.scheme?.lowercase()) {
                null -> if (uri.host == null && url.startsWith("/") && !url.startsWith("//")) InApp(AppLink.parse(url)) else null
                "mailto" -> External(url)
                "http", "https" -> when {
                    uri.host == null -> null
                    uri.host.equals(host, ignoreCase = true) ->
                        InApp(AppLink.parse(uri.rawPath.ifEmpty { "/" } + (uri.rawQuery?.let { "?$it" } ?: "")))
                    else -> External(url)
                }
                else -> null
            }
        }
    }
}

/**
 * Website pages where something is bought: the app says only that they aren't here, with no button,
 * link or price (Google Play's payments policy).
 */
object PurchasePages {
    const val NOTICE = "This isn't available in the app."
    private val pages = listOf("/pricing", "/account/billing", "/account/team", "/studio/listings/new")

    fun contains(path: String): Boolean {
        val page = path.substringBefore('?').substringBefore('#')
        return pages.any { page == it || page.startsWith("$it/") }
    }
}

private fun uriOf(text: String): URI? = try {
    URI(text)
} catch (_: URISyntaxException) {
    null
}

private fun decode(text: String): String = try {
    URLDecoder.decode(text.replace("+", "%2B"), "UTF-8")
} catch (_: IllegalArgumentException) {
    text
}

private fun queryOf(raw: String): Map<String, String> =
    raw.split('&').filter { '=' in it }.reversed().associate { decode(it.substringBefore('=')) to decode(it.substringAfter('=')) }
