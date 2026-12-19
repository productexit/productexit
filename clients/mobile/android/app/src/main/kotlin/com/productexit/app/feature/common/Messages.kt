package com.productexit.app.feature.common

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.session.SignOutReason

/** What to tell the person about a failed call. */
fun ApiException.userMessage(): String = when {
    this is ApiException.Http && code == ErrorCode.RATE_LIMITED && retryAfterSeconds != null ->
        "Too many tries. Wait ${waitText(retryAfterSeconds)} and try again."
    this is ApiException.StepUpRequired -> "This needs a fresh two-factor code, which the app can't ask for yet. Use the website."
    else -> message.orEmpty()
}

private fun waitText(seconds: Long): String {
    val minutes = (seconds + 59) / 60
    return when {
        seconds < 60 -> if (seconds == 1L) "1 second" else "$seconds seconds"
        minutes == 1L -> "1 minute"
        else -> "$minutes minutes"
    }
}

/** Why the person has to sign in again, or null when they know. */
fun SignOutReason?.message(): String? = when (this) {
    null, SignOutReason.Requested -> null
    SignOutReason.Expired -> "Your session ended. Sign in again."
    SignOutReason.Suspended -> "This account has been suspended. Check your email for the reason."
    SignOutReason.Storage -> "Your saved sign-in couldn't be read on this device. Sign in again."
}
