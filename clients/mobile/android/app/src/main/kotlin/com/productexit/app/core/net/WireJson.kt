package com.productexit.app.core.net

import java.time.Instant
import java.time.OffsetDateTime
import java.time.format.DateTimeParseException
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json

/** JSON as the API speaks it. New fields on the server must never break an installed app. */
val WireJson = Json {
    ignoreUnknownKeys = true
    coerceInputValues = true
    // An absent nullable field reads as null, and a null is left out of requests
    // (the server refuses fields it doesn't know).
    explicitNulls = false
    encodeDefaults = false
}

/** An RFC 3339 time, with or without fractional seconds, in any offset. */
object InstantSerializer : KSerializer<Instant> {
    override val descriptor = PrimitiveSerialDescriptor("com.productexit.Instant", PrimitiveKind.STRING)

    override fun deserialize(decoder: Decoder): Instant = try {
        // Not Instant.parse: before Android 13 it takes only a "Z" offset.
        OffsetDateTime.parse(decoder.decodeString()).toInstant()
    } catch (e: DateTimeParseException) {
        throw SerializationException("Not a date", e)
    }

    override fun serialize(encoder: Encoder, value: Instant) = encoder.encodeString(value.toString())
}

/** An enum value with the name the API uses for it. */
interface WireEnum {
    val wire: String
}

/** Reads an enum by its API name. A value this version of the app doesn't know becomes [unknown]. */
abstract class WireEnumSerializer<E>(name: String, private val values: List<E>, private val unknown: E) :
    KSerializer<E> where E : Enum<E>, E : WireEnum {
    override val descriptor = PrimitiveSerialDescriptor(name, PrimitiveKind.STRING)
    override fun deserialize(decoder: Decoder): E {
        val wire = decoder.decodeString()
        return values.firstOrNull { it.wire == wire } ?: unknown
    }

    override fun serialize(encoder: Encoder, value: E) = encoder.encodeString(value.wire)
}

@Serializable
internal class ErrorBody(val error: Detail) {
    @Serializable
    class Detail(val code: String, val message: String, val missing: List<String>? = null)
}
