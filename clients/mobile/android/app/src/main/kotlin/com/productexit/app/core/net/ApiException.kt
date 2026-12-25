package com.productexit.app.core.net

import java.net.ConnectException
import java.net.UnknownHostException

/** Error codes the app acts on. The server has more; treat an unlisted one by its message. */
object ErrorCode {
    const val ACCOUNT_SUSPENDED = "ACCOUNT_SUSPENDED"
    const val CONFLICT = "CONFLICT"
    const val EMAIL_NOT_VERIFIED = "EMAIL_NOT_VERIFIED"
    const val FORBIDDEN = "FORBIDDEN"
    const val MEMBERSHIP_REQUIRED = "MEMBERSHIP_REQUIRED"
    const val MFA_CHALLENGE_EXPIRED = "MFA_CHALLENGE_EXPIRED"
    const val MFA_INVALID_CODE = "MFA_INVALID_CODE"
    const val MFA_STEP_UP_REQUIRED = "MFA_STEP_UP_REQUIRED"
    const val NOT_FOUND = "NOT_FOUND"
    const val RATE_LIMITED = "RATE_LIMITED"
    const val TERMS_REACCEPTANCE_REQUIRED = "TERMS_REACCEPTANCE_REQUIRED"
    const val TURNSTILE_FAILED = "TURNSTILE_FAILED"
    const val UNKNOWN = "UNKNOWN"
    const val VALIDATION_FAILED = "VALIDATION_FAILED"
}

/** Everything an API call can fail with. [message] is fit to show to the person. */
sealed class ApiException(message: String, cause: Throwable? = null) : Exception(message, cause) {

    /** The server answered with an error. */
    open class Http(
        val status: Int,
        val code: String,
        message: String,
        /** Requirement codes or blanks, on the errors that carry them. */
        val missing: List<String> = emptyList(),
        /** Seconds to wait, from a 429's Retry-After. */
        val retryAfterSeconds: Long? = null,
    ) : ApiException(message)

    /** `403 MFA_STEP_UP_REQUIRED`: the action needs a fresh two-factor code, and nobody gave one. */
    class StepUpRequired(message: String) : Http(403, ErrorCode.MFA_STEP_UP_REQUIRED, message)

    /** No answer: offline, a timeout, or a dropped connection. */
    class Network(cause: Throwable) : ApiException("Can't reach Product Exit. Check your connection and try again.", cause)

    /**
     * An answer that makes no sense. It has no cause on purpose: a parser's
     * message quotes the JSON, which can hold an access token.
     */
    class BadResponse : ApiException("Product Exit sent something this app doesn't understand. Try again, or update the app.")

    /** Nobody is signed in, and the request needs somebody. */
    class SignedOut : ApiException("Sign in to continue.")

    /** Somebody signed in or out while the call was running, so its result no longer applies. */
    class SessionChanged : ApiException("Your sign-in changed. Try again.")

    /** The sign-in could not be saved on, or read from, this device. */
    class Storage : ApiException("Your sign-in couldn't be saved on this device. Try again.")

    /**
     * The new password was sent, and nothing says whether the server took it. The person is still signed in.
     * Any other error from a password change means it didn't change.
     */
    class PasswordChangeUnconfirmed : ApiException(
        "We couldn't confirm the change, so your password may or may not be the new one. " +
            "Try again. If your current password is refused, the new one is already in use.",
    )
}

/** The server may have done what was asked, and only its answer was lost. Any other error means it didn't. */
val ApiException.mayHaveWorked: Boolean
    get() = when (this) {
        is ApiException.Http -> status >= 500
        // With these it was never sent.
        is ApiException.Network -> cause !is UnknownHostException && cause !is ConnectException
        is ApiException.BadResponse, is ApiException.Storage, is ApiException.SessionChanged,
        is ApiException.PasswordChangeUnconfirmed,
        -> true
        is ApiException.SignedOut -> false
    }

val ApiException.code: String? get() = (this as? ApiException.Http)?.code
val ApiException.status: Int? get() = (this as? ApiException.Http)?.status

/** The page is gone, or was never this person's to see. */
val ApiException.isGone: Boolean get() = status == 403 || status == 404
