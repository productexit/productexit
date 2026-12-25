package com.productexit.app.model

import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.WireEnum
import com.productexit.app.core.net.WireEnumSerializer
import java.time.Instant
import kotlinx.serialization.Serializable

/** The signed-in person. Only who they are is required, so an installed app survives a change to the rest. */
@Serializable
data class User(
    val id: String,
    val email: String,
    val displayName: String,
    val platformRole: String = "user",
    val kycStatus: KycStatus = KycStatus.Unknown,
    val backgroundCheckStatus: String = "",
    val firstName: String = "",
    val lastName: String = "",
    val about: String = "",
    val expertise: List<String> = emptyList(),
    /** May be a path on the API host. Empty when there is no picture. */
    val avatarUrl: String = "",
    val emailVerified: Boolean = false,
    val residenceCountry: String = "",
    val identityError: String = "",
    @Serializable(with = InstantSerializer::class) val identityVerifiedAt: Instant? = null,
    @Serializable(with = InstantSerializer::class) val createdAt: Instant? = null,
)

@Serializable(with = KycStatusSerializer::class)
enum class KycStatus(override val wire: String) : WireEnum {
    Unverified("unverified"),
    Pending("pending"),
    Verified("verified"),
    Rejected("rejected"),
    Unknown(""),
}

object KycStatusSerializer : WireEnumSerializer<KycStatus>("KycStatus", KycStatus.entries, KycStatus.Unknown)
