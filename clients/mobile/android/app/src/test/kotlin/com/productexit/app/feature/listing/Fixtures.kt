package com.productexit.app.feature.listing

import com.productexit.app.core.net.WireJson
import com.productexit.app.feature.offers.DateWords
import java.time.Instant
import java.time.OffsetDateTime
import java.time.ZoneId
import java.util.Locale
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject

// The fixtures are answers from a real API with demo data, shared with the iPhone app's tests.

/** When the fixtures were captured. */
val captured: Instant = OffsetDateTime.parse("2026-12-21T09:30:00-07:00").toInstant()
val denver: ZoneId = ZoneId.of("America/Denver")
val words = DateWords(Locale.US, denver)

typealias Json = MutableMap<String, JsonElement>

fun fixture(name: String): String =
    checkNotNull(object {}.javaClass.getResource("/listing/$name.json")) { name }.readText()

/** A captured listing's whole reply, with some of its fields replaced. */
fun listingReply(name: String, change: Json.() -> Unit = {}): String {
    val root = WireJson.parseToJsonElement(fixture(name)).jsonObject
    return JsonObject(root + ("listing" to root.getValue("listing").changed(change))).toString()
}

fun listing(name: String, change: Json.() -> Unit = {}): ListingDetail =
    WireJson.decodeFromJsonElement(ListingDetail.serializer(), WireJson.parseToJsonElement(listingReply(name, change)).jsonObject.getValue("listing"))

fun JsonElement.changed(change: Json.() -> Unit): JsonObject = JsonObject(jsonObject.toMutableMap().apply(change))

/** Changes an object inside this one. */
fun Json.edit(key: String, change: Json.() -> Unit) = set(key, getValue(key).changed(change))

fun Json.put(key: String, value: String) = set(key, JsonPrimitive(value))
fun Json.put(key: String, value: Number) = set(key, JsonPrimitive(value))
fun Json.put(key: String, value: Boolean) = set(key, JsonPrimitive(value))
fun Json.putNull(key: String) = set(key, JsonNull)
fun Json.json(key: String, text: String) = set(key, WireJson.parseToJsonElement(text))
fun Json.items(key: String) = getValue(key).jsonArray

/** The `viewer` of a signed-in buyer. */
fun viewer(pending: String? = null, dealId: String? = null): String =
    """{"isSeller":false,"watching":false,"productId":null,"pendingOffer":$pending,"dealId":${dealId?.let { "\"$it\"" }}}"""

/** The API's `OfferRef`, as `viewer.pendingOffer`. */
fun pendingOffer(id: String, amountCents: Long, awaiting: String): String =
    """{"id":"$id","amountCents":$amountCents,"createdAt":"2026-12-21T09:00:00-07:00","proposedBy":"${if (awaiting == "seller") "buyer" else "seller"}",
        "awaiting":"$awaiting","message":"","expiresAt":"2026-12-28T09:00:00-07:00","inspectionDays":null,"supportDays":null,"termsNote":"","round":1}"""
