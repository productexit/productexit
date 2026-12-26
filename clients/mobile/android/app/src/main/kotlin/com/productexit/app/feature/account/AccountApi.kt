package com.productexit.app.feature.account

import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.InstantSerializer
import com.productexit.app.core.net.UploadFile
import com.productexit.app.core.net.segment
import com.productexit.app.core.session.SecondFactor
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.session.SessionState
import com.productexit.app.model.User
import java.time.Instant
import kotlinx.serialization.Serializable

/**
 * One person's own account: `/api/v1/me` and what is under it. It never sends anything as somebody else, so a page
 * that [userId] left open can't touch the account of whoever signs in next.
 */
class AccountApi(private val session: SessionRepository, private val api: ApiClient, val userId: String) {
    @Serializable private class UserAnswer(val user: User)
    @Serializable private class IdentityAnswer(val verificationUrl: String = "")
    @Serializable private class ExportAnswer(val id: String)
    @Serializable private class ExportStatus(val status: String)
    @Serializable private class ProfileAnswer(val profile: BuyerProfile)
    @Serializable private class PasswordBody(val password: String)
    @Serializable private class DeleteBody(val password: String, val confirm: String)
    @Serializable private class DeleteAnswer(@Serializable(with = InstantSerializer::class) val scheduledFor: Instant)
    @Serializable private class CodeBody(val code: String? = null, val recoveryCode: String? = null)

    /** [userId]'s account as the app knows it. Null once they aren't signed in. */
    val user: User? get() = (session.state.value as? SessionState.SignedIn)?.user?.takeIf { it.id == userId }

    private fun mine(): ApiClient {
        if (session.state.value is SessionState.SignedIn && user == null) throw ApiException.SessionChanged()
        return api
    }

    // --- Profile ---

    /** The server's answer, which the rest of the app then has too. */
    suspend fun user(): User {
        val latest = mine().get<UserAnswer>("/api/v1/me").user
        if (latest.id != userId) throw ApiException.SessionChanged()
        session.update(latest)
        return latest
    }

    /** The same, where a failure doesn't matter. */
    suspend fun refreshUser(): User? = try {
        user()
    } catch (_: ApiException) {
        null
    }

    suspend fun save(profile: ProfileUpdate) = mine().call("PATCH", "/api/v1/me", profile)

    /** @param jpeg under 2 MB. */
    suspend fun savePhoto(jpeg: ByteArray) {
        mine().upload("/api/v1/me/avatar", "photo", listOf(UploadFile("photo.jpg", "image/jpeg", jpeg)))
    }

    suspend fun changePassword(current: String, new: String) = mine().changePassword(current, new)

    // --- Settings ---

    suspend fun settings(): AccountSettings = mine().get("/api/v1/me/settings")
    suspend fun save(settings: AccountSettings): AccountSettings = mine().put("/api/v1/me/settings", settings)

    // --- Two-factor ---

    suspend fun twoFactor(): TwoFactorStatus = mine().get("/api/v1/me/mfa")

    /** A new key each time. It does nothing until [confirmTwoFactor]. */
    suspend fun startTwoFactor(password: String): TwoFactorKey = mine().post("/api/v1/me/mfa/setup", PasswordBody(password))
    suspend fun confirmTwoFactor(code: String): RecoveryCodes = mine().post("/api/v1/me/mfa/confirm", CodeBody(code = code))
    suspend fun replaceRecoveryCodes(factor: SecondFactor): RecoveryCodes = mine().post("/api/v1/me/mfa/recovery-codes", body(factor))
    suspend fun turnOffTwoFactor(factor: SecondFactor) = mine().call("POST", "/api/v1/me/mfa/disable", body(factor))

    private fun body(factor: SecondFactor) = when (factor) {
        is SecondFactor.Code -> CodeBody(code = factor.value)
        is SecondFactor.RecoveryCode -> CodeBody(recoveryCode = factor.value)
    }

    // --- Identity ---

    /** Stripe's page, which works once and is a secret. Null when there is nothing left for them to do there. */
    suspend fun startIdentityCheck(): String? =
        mine().send("POST", "/api/v1/me/identity-verification").decode<IdentityAnswer>().verificationUrl.ifEmpty { null }

    /** Has the server ask Stripe how it went. */
    suspend fun refreshIdentity() = mine().call("POST", "/api/v1/me/identity-verification/refresh")

    // --- Buying ---

    /** Always a profile: before the first save it is empty. */
    suspend fun buyerProfile(): BuyerProfile = mine().get<ProfileAnswer>("/api/v1/me/buyer-profile").profile
    suspend fun save(profile: BuyerProfileUpdate): BuyerProfile =
        mine().put<_, ProfileAnswer>("/api/v1/me/buyer-profile", profile.toJson()).profile

    suspend fun upload(statement: StatementFile): BuyerProfile {
        val file = UploadFile(statement.name, statement.contentType, statement.bytes)
        return mine().upload("/api/v1/me/proof-of-funds", "statement", listOf(file)).decode<ProfileAnswer>().profile
    }

    // --- Data ---

    /** Once a day. Returns the id to ask for it with. */
    suspend fun requestExport(password: String): String =
        mine().post<_, ExportAnswer>("/api/v1/me/export", PasswordBody(password)).id

    /** The ZIP, or null while it is being built. */
    suspend fun export(id: String): ByteArray? {
        val reply = mine().send("GET", "/api/v1/me/export/${segment(id)}")
        if (reply.bytes.size > 1 && reply.bytes[0] == 'P'.code.toByte() && reply.bytes[1] == 'K'.code.toByte()) return reply.bytes
        reply.decode<ExportStatus>()
        return null
    }

    /** Returns when the account will be deleted. Every session has ended by then, this one too. */
    suspend fun delete(password: String, confirmation: String): Instant =
        mine().post<_, DeleteAnswer>("/api/v1/me/delete", DeleteBody(password, confirmation)).scheduledFor
}

/** The body of `PATCH /api/v1/me`. The server saves the whole profile at once, so what isn't changed goes back as it is. */
@Serializable
data class ProfileUpdate(
    val firstName: String,
    val lastName: String,
    val email: String,
    /** Sent only with a new address, which needs it. */
    val currentPassword: String?,
    val about: String,
    val expertise: List<String>,
) {
    override fun toString() = "ProfileUpdate" // it can hold a password

    companion object {
        /** @param user the account as the server has it now. */
        fun of(
            user: User,
            firstName: String? = null,
            lastName: String? = null,
            about: String? = null,
            expertise: List<String>? = null,
            email: String? = null,
            password: String? = null,
        ): ProfileUpdate {
            val address = email ?: user.email
            return ProfileUpdate(
                firstName = firstName?.trim() ?: user.firstName,
                lastName = lastName?.trim() ?: user.lastName,
                email = address,
                currentPassword = password.takeUnless { address.equals(user.email, ignoreCase = true) },
                about = about?.trim() ?: user.about,
                expertise = expertise ?: user.expertise,
            )
        }
    }
}
