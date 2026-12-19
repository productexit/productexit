package com.productexit.app.core.net

/** Error codes the app acts on. The server has more; treat an unlisted one by its message. */
object ErrorCode {
    const val ACCOUNT_SUSPENDED = "ACCOUNT_SUSPENDED"
    const val EMAIL_NOT_VERIFIED = "EMAIL_NOT_VERIFIED"
    const val MFA_CHALLENGE_EXPIRED = "MFA_CHALLENGE_EXPIRED"
    const val MFA_STEP_UP_REQUIRED = "MFA_STEP_UP_REQUIRED"
    const val RATE_LIMITED = "RATE_LIMITED"
    const val TERMS_REACCEPTANCE_REQUIRED = "TERMS_REACCEPTANCE_REQUIRED"
    const val UNKNOWN = "UNKNOWN"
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

    /** `403 MFA_STEP_UP_REQUIRED`: the action needs a fresh two-factor code. The prompt isn't built yet. */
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
}
