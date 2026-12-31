package com.productexit.app.parity

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * What a buyer can do on the website before a deal, the app can do too: every endpoint they could reach is called by
 * the app, or is on the list below with why not. The iPhone app has the same test (`ParityTests.swift`).
 */
class ParityTest {
    enum class Why { Deals, Selling, Purchases, Website, ByAddress, Push, Staff }

    /** The endpoints a buyer can reach that the app doesn't call, by path as `openapi.yaml` has it. */
    private val notCalled = mapOf(
        "/api/v1/me/push-devices" to (Why.Push to "the server sends through Apple only; Android push is a later version"),
        "/api/v1/me/push-devices/{token}" to (Why.Push to "as above"),
        "/api/v1/me/staff-alerts" to (Why.Staff to "push alerts in the admin iPhone app"),
        "/health" to (Why.Website to "for the load balancer and monitoring"),
        "/health/ready" to (Why.Website to "for deploys and monitoring"),
        "/api/v1/auth/password-reset/confirm" to (Why.Website to "the link in a reset email opens the website"),
        "/api/v1/auth/login/mfa/reset-identity" to (Why.Website to "the email from support sends people to the website"),
        "/api/v1/auth/password" to (Why.Website to "the website's; the app sends its refresh token itself to POST /me/password, which keeps its session (AGENTS.md)"),
        "/api/v1/boosts/survey" to (Why.Website to "a page the server shows from a link in the boost email"),
        "/api/v1/email/unsubscribe" to (Why.Website to "a page the server shows from a link in an email"),
        "/api/v1/me/background-check" to (Why.Purchases to "bought on the website"),
        "/api/v1/avatars/{userId}" to (Why.ByAddress to "answers carry avatarUrl; the app loads that"),
        "/api/v1/logos/{productId}" to (Why.ByAddress to "answers carry logoUrl; the app loads that"),
        "/api/v1/product-images/{imageId}" to (Why.ByAddress to "answers carry each gallery image's url"),
        "/api/v1/email-images/{name}" to (Why.ByAddress to "pictures in emails, loaded by mail programs"),
        "/api/v1/nda/template" to (Why.Selling to "the seller's NDA settings in Studio"),
        "/api/v1/billing/products" to (Why.Purchases to "the catalog: in-app purchase or the website"),
        "/api/v1/billing/checkout" to (Why.Purchases to "Stripe Checkout"),
        "/api/v1/billing/checkout/{sessionId}" to (Why.Purchases to "the return from Stripe Checkout"),
        "/api/v1/me/billing" to (Why.Purchases to "/account/billing opens the website notice"),
        "/api/v1/me/billing/portal" to (Why.Purchases to "/account/billing opens the website notice"),
        "/api/v1/integrations/github/callback" to (Why.Deals to "a buyer proves a GitHub account for a repository handover in the deal room"),
        "/api/v1/me/github" to (Why.Deals to "the GitHub account for a repository handover"),
        "/api/v1/me/github/link" to (Why.Deals to "the GitHub account for a repository handover"),
        "/api/v1/oauth/stripe/callback" to (Why.Selling to "Stripe Connect's redirect, when a seller links revenue (a browser redirect)"),
        "/api/v1/seo/render" to (Why.Website to "nginx's page shells for crawlers"),
        "/api/v1/og/listings/{file}" to (Why.Website to "link-preview images for other sites; the app has the listing itself"),
        "/robots.txt" to (Why.Website to "for crawlers"),
        "/sitemap.xml" to (Why.Website to "for crawlers"),
        "/sitemaps/{name}" to (Why.Website to "for crawlers"),
        "/api/v1/csp-report" to (Why.Website to "browsers report content security policy breaches"),
        "/r/{code}" to (Why.Purchases to "a referral link, read by the signup page; referrals are /account/referrals"),
        "/api/v1/me/referrals" to (Why.Purchases to "/account/referrals opens the website notice"),
        "/api/v1/me/referrals/tax-form" to (Why.Purchases to "referral payouts"),
        "/api/v1/managed-sale/threshold" to (Why.Selling to "a seller asks for a managed sale in Studio"),
        "/api/v1/service-requests/{requestId}/cancel" to (Why.Deals to "used inside the deal room"),
        "/api/v1/service-requests/{requestId}/data-room" to (Why.Purchases to "paid add-ons: the reviewer's view of a data room"),
        "/api/v1/service-requests/{requestId}/deliverable" to (Why.Deals to "used inside the deal room"),
        "/api/v1/waitlist" to (Why.Website to "the website shows it instead of the marketplace while waitlist_mode is on, before launch; the app ships after"),
        "/api/v1/newsletter/confirm" to (Why.Website to "the confirmation link in the email opens the website"),
        "/api/v1/me/team" to (Why.Purchases to "Pro team seats: /account/team opens the website notice"),
        "/api/v1/me/team/invites" to (Why.Purchases to "Pro team seats"),
        "/api/v1/me/team/invites/{inviteId}" to (Why.Purchases to "Pro team seats"),
        "/api/v1/me/team/members/{memberId}" to (Why.Purchases to "Pro team seats"),
        "/api/v1/me/team/leave" to (Why.Purchases to "Pro team seats"),
        "/api/v1/team-invites/accept" to (Why.Purchases to "an emailed team invitation; Pro team seats"),
    )

    /** Paths the app builds from a helper, by the parts that must be in its sources, with interpolations as `{}`. */
    private val builtFromParts = mapOf(
        "/api/v1/auth/login" to listOf("\"/api/v1/auth/{}\"", "signIn(\"login\""),
        "/api/v1/auth/login/mfa" to listOf("\"/api/v1/auth/{}\"", "signIn(\"login/mfa\""),
        "/api/v1/auth/signup" to listOf("\"/api/v1/auth/{}\"", "signIn(\"signup\""),
        "/api/v1/auth/refresh" to listOf("\"/api/v1/auth/{}\"", "call(\"refresh\""),
        "/api/v1/legal/{kind}/versions/{version}" to listOf("\"/api/v1/legal/{}\"", "\"/versions/{}\""),
    ) + listOf(
        "bids", "report", "metrics.csv", "nda", "nda/document", "nda/sign", "data-room", "data-room/questions",
        "data-room/questions/{questionId}/close", "conversations",
    ).associate {
        // ListingApi.path(listing) + the rest.
        "/api/v1/listings/{listingId}/$it" to listOf("\"/api/v1/listings/{}\"", "\"{}/${it.replace("{questionId}", "{}")}\"")
    }

    /** Not for buyers before a deal: the admin portal, other services' webhooks, Studio and deal rooms. */
    private fun outOfScope(path: String) = listOf("/api/v1/admin", "/api/v1/webhooks", "/api/v1/studio", "/api/v1/deals")
        .any { path == it || path.startsWith("$it/") }

    private val repository = generateSequence(File("").absoluteFile) { it.parentFile }.first { File(it, "server/api/openapi.yaml").exists() }
    private val files = File(repository, "clients/mobile/android/app/src/main/kotlin").walk().filter { it.extension == "kt" }.toList()
    private val sources = files.joinToString("\n") { normalized(it.readText()) }
    private val spec = specPaths()

    @Test fun `every buyer endpoint is used or excluded`() {
        assertTrue("openapi.yaml wasn't read", spec.size > 100)
        assertTrue("the app's sources weren't read", sources.length > 100_000)
        val unaccounted = spec.keys.filter { !outOfScope(it) && !isCalled(it) && it !in notCalled }.sorted()
        assertEquals("Call these from the app, or add them to notCalled with a reason", emptyList<String>(), unaccounted)
    }

    @Test fun `the exclusions are current`() {
        (notCalled.keys + builtFromParts.keys).forEach { assertTrue("$it is no longer in openapi.yaml", it in spec) }
        notCalled.keys.forEach {
            assertFalse("$it is out of scope anyway", outOfScope(it))
            assertFalse("$it is called now: take it off notCalled", isCalled(it))
        }
        builtFromParts.keys.forEach { assertFalse("$it is written out now: take it off builtFromParts", literal(it) in sources) }
    }

    /** Google Play refuses an app that reads as unfinished: nothing on screen says something is still to come. */
    @Test fun `nothing says it is still to come`() {
        val phrases = listOf("not in the app yet", "coming soon", "for now", "Stub(")
        val lines = files.flatMap { file -> file.readLines().map { file.name to it.trim() } }
            .filterNot { (_, line) -> line.startsWith("//") || line.startsWith("*") || line.startsWith("/*") }
        val found = lines.filter { (_, line) -> phrases.any { line.contains(it, ignoreCase = true) } }
        assertEquals(emptyList<Pair<String, String>>(), found)
    }

    @Test fun `interpolations and constants read as parameters`() {
        val source = normalized("private const val PATH = \"/api/v1/me\"\nget(\"\$PATH/x/\${segment(\"a\", b(c))}/watch\") + \"/y/\$id\"")
        assertTrue("\"/api/v1/me/x/{}/watch\"" in source)
        assertTrue("\"/y/{}\"" in source)
    }

    private fun specPaths(): Map<String, List<String>> {
        val paths = linkedMapOf<String, MutableList<String>>()
        var current: MutableList<String>? = null
        File(repository, "server/api/openapi.yaml").forEachLine { line ->
            when {
                line.startsWith("  /") && line.endsWith(":") -> current = paths.getOrPut(line.trim().dropLast(1)) { mutableListOf() }
                line.isNotEmpty() && line[0] != ' ' -> current = null
                Regex("    (get|post|put|patch|delete):").matches(line) -> current?.add(line.trim().dropLast(1))
            }
        }
        return paths
    }

    /** A file with its path constants filled in and every other `${…}` and `$name` as `{}`. */
    private fun normalized(source: String): String {
        val constants = Regex("""const val (\w+) = "(/[^"$]*)"""").findAll(source).associate { it.groupValues[1] to it.groupValues[2] } +
            ("AUTH_PATH" to "/api/v1/auth")
        val out = StringBuilder()
        var index = 0
        while (index < source.length) {
            if (source[index] != '$' || index + 1 == source.length) {
                out.append(source[index++])
                continue
            }
            val name: String
            if (source[index + 1] == '{') {
                var depth = 1
                var end = index + 2
                while (end < source.length && depth > 0) when (source[end++]) {
                    '{' -> depth++
                    '}' -> depth--
                }
                name = source.substring(index + 2, end - 1)
                index = end
            } else {
                name = source.substring(index + 1).takeWhile { it.isLetterOrDigit() || it == '_' }
                index += 1 + name.length
            }
            out.append(constants[name] ?: "{}")
        }
        return out.toString()
    }

    private fun literal(path: String) = "\"" + path.replace(Regex("""\{[^}]+\}"""), "{}")

    private fun isCalled(path: String): Boolean {
        val literal = literal(path)
        return "$literal\"" in sources || "$literal?" in sources || builtFromParts[path]?.all { it in sources } == true
    }
}
