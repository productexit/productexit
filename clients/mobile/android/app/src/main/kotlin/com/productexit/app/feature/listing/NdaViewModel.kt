package com.productexit.app.feature.listing

import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import com.productexit.app.feature.offers.DateWords
import com.productexit.app.feature.offers.OfferSide
import com.productexit.app.feature.offers.Requirements
import com.productexit.app.feature.offers.offerMessage
import java.io.File
import java.security.MessageDigest
import java.time.ZoneId
import java.util.Locale
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** The seller's own PDF, for a custom NDA. */
sealed interface NdaPdf {
    /** The built-in NDA: its text is the document. */
    data object NotNeeded : NdaPdf
    data object Loading : NdaPdf
    data class Failed(val message: String) : NdaPdf

    /** @param opened they had it on screen, so it can be agreed to */
    data class Ready(val file: File, val opened: Boolean = false) : NdaPdf
}

data class NdaState(
    val agreement: Loadable<NdaAgreement> = Loadable.Loading,
    val pdf: NdaPdf = NdaPdf.NotNeeded,
    val consent: Loadable<EsignConsent> = Loadable.Loading,
    val name: String = "",
    val nameProblem: String? = null,
    /** The version of the NDA they agreed to. */
    private val agreedHash: String? = null,
    /** The version of the consent they agreed to. */
    private val agreedVersion: String? = null,
    /** What they were shown changed, so they read it and agree again. */
    val documentChanged: Boolean = false,
    val notice: String? = null,
    val requirements: Requirements? = null,
    val status: SendStatus = SendStatus.Editing,
) {
    val nda: NdaAgreement? get() = (agreement as? Loadable.Loaded)?.value
    private val esign: EsignConsent? get() = (consent as? Loadable.Loaded)?.value

    /** All of the NDA was in front of them: the text here, or the PDF that the agreement names. */
    val isShown: Boolean
        get() = when (nda?.kind) {
            null -> false
            NdaKind.Custom -> (pdf as? NdaPdf.Ready)?.opened == true
            else -> true
        }

    /** Ticks count only for the versions on screen. */
    val agreesToTerms: Boolean get() = isShown && agreedHash != null && agreedHash == nda?.documentHash
    val agreesToConsent: Boolean get() = agreedVersion != null && agreedVersion == esign?.version
    val hasEntries: Boolean get() = status != SendStatus.Sent && (name.isNotBlank() || agreesToTerms || agreesToConsent)

    /** As it is sent and recorded: runs of spaces made one. */
    val signedName: String get() = name.trim().replace(Regex("\\s+"), " ")

    fun agreeToTerms(on: Boolean) =
        if (on && isShown) copy(agreedHash = nda?.documentHash, documentChanged = false) else copy(agreedHash = null)
    fun agreeToConsent(on: Boolean) = copy(agreedVersion = if (on) esign?.version else null)
}

/** Reading and signing a listing's NDA. */
class NdaViewModel(
    private val listingId: String,
    private val api: ListingApi,
    /** Reads the listing, without counting a visit. It says whether a signature arrived. */
    private val load: suspend () -> ListingDetail,
    private val save: suspend (name: String, bytes: ByteArray) -> File,
    person: Flow<String?>,
    draft: Draft,
) : PersonalViewModel(person, draft) {
    private val typed = draft
    private val _state = MutableStateFlow(NdaState())
    val state: StateFlow<NdaState> = _state.asStateFlow()

    init {
        follow()
    }

    override fun reset(userId: String?) {
        _state.value = NdaState(name = typed[NAME].orEmpty())
        if (userId == null) return
        retry()
    }

    fun retry() {
        act {
            loadAgreement()
            loadPdf()
        }
        retryConsent()
    }

    fun retryPdf() {
        act { loadPdf() }
    }

    fun retryConsent() {
        act { loadConsent() }
    }

    fun setName(text: String) {
        typed[NAME] = text
        _state.update { it.copy(name = text, nameProblem = null) }
    }

    fun agreeToTerms(on: Boolean) = _state.update { it.agreeToTerms(on) }
    fun agreeToConsent(on: Boolean) = _state.update { it.agreeToConsent(on) }

    /** The PDF is on their screen. */
    fun pdfOpened() = _state.update { now -> now.copy(pdf = (now.pdf as? NdaPdf.Ready)?.copy(opened = true) ?: now.pdf, notice = null) }

    private suspend fun loadAgreement() {
        if (_state.value.nda == null) _state.update { it.copy(agreement = Loadable.Loading) }
        try {
            val latest = api.nda(listingId)
            _state.update { it.copy(agreement = Loadable.Loaded(latest)) }
        } catch (e: ApiException) {
            _state.update {
                if (it.nda == null) it.copy(agreement = Loadable.Failed(e.userMessage()))
                else it.copy(notice = "Couldn't load the NDA again. ${e.userMessage()}")
            }
        }
    }

    /**
     * Fetches a custom NDA's PDF and checks that it is the version the agreement names. When the seller replaced it in
     * between, the agreement is read again, once.
     */
    private suspend fun loadPdf(readAgain: Boolean = true) {
        val nda = _state.value.nda
        if (nda?.kind != NdaKind.Custom) return _state.update { it.copy(pdf = NdaPdf.NotNeeded) }
        _state.update { it.copy(pdf = NdaPdf.Loading) }
        try {
            val bytes = api.ndaDocument(listingId)
            if (sha256(bytes).equals(nda.documentHash, ignoreCase = true)) {
                val file = save(fileName(nda.documentName.ifEmpty { "NDA.pdf" }, "application/pdf", bytes), bytes)
                _state.update { it.copy(pdf = NdaPdf.Ready(file)) }
            } else if (readAgain) {
                changed()
                loadAgreement()
                loadPdf(readAgain = false)
            } else {
                _state.update { it.copy(pdf = NdaPdf.Failed("The seller is changing their NDA. Try again in a moment.")) }
            }
        } catch (e: ApiException) {
            _state.update { it.copy(pdf = NdaPdf.Failed(e.userMessage())) }
        }
    }

    private suspend fun loadConsent() {
        try {
            val latest = api.esignConsent()
            _state.update { it.copy(consent = Loadable.Loaded(latest)) }
        } catch (e: ApiException) {
            _state.update { if (it.consent is Loadable.Loaded) it else it.copy(consent = Loadable.Failed(e.userMessage())) }
        }
    }

    private fun changed() = _state.update { it.agreeToTerms(false).agreeToConsent(false).copy(documentChanged = true) }

    /** Signs once, however often it is tapped. */
    fun sign() {
        val now = _state.value
        val nda = now.nda ?: return
        if (now.status != SendStatus.Editing) return
        _state.update { it.copy(notice = null, requirements = null, nameProblem = null) }
        val length = now.signedName.codePointCount(0, now.signedName.length)
        val consent = (now.consent as? Loadable.Loaded)?.value
        val problem = when {
            !now.isShown -> if (now.pdf is NdaPdf.Ready) "Open the NDA and read it before you sign." else "The NDA hasn't loaded yet, so it can't be signed."
            length !in 2..120 -> {
                _state.update { it.copy(nameProblem = if (length < 2) "Type your full legal name to sign." else "Use at most 120 characters.") }
                return
            }
            consent == null -> "The electronic signature consent hasn't loaded, so you can't sign yet."
            !now.agreesToConsent -> "Agree to sign electronically before you sign."
            !now.agreesToTerms -> "Tick that you've read the NDA and agree to its terms."
            else -> null
        }
        if (problem != null || consent == null) return _state.update { it.copy(notice = problem) }
        _state.update { it.copy(status = SendStatus.Sending) }
        act {
            try {
                api.signNda(listingId, SignRequest(now.signedName, true, consent.version, nda.documentHash))
                signed()
            } catch (e: ApiException) {
                if (e.mayHaveWorked) confirm() else refused(e)
            }
        }
    }

    fun checkAgain() {
        if (_state.value.status != SendStatus.Unconfirmed) return
        act { confirm() }
    }

    private suspend fun confirm() {
        _state.update { it.copy(status = SendStatus.Checking) }
        val fresh = try {
            load()
        } catch (_: ApiException) {
            return _state.update {
                it.copy(
                    status = SendStatus.Unconfirmed,
                    notice = "Your signature may have gone through, but we couldn't tell. Check again before you sign again.",
                )
            }
        }
        val nda = fresh.nda
        if (nda != null && (nda.unlocked || nda.status in setOf(NdaStatus.Pending, NdaStatus.Approved, NdaStatus.Declined))) return signed()
        _state.update { it.copy(status = SendStatus.Editing, notice = "Your signature didn't go through. You can sign again.") }
    }

    private fun signed() {
        typed.clear()
        _state.update { it.copy(status = SendStatus.Sent, notice = null) }
    }

    private suspend fun refused(e: ApiException) {
        val requirements = Requirements.of(e)
        when {
            e.code == "DOCUMENT_CHANGED" || e.code == "DOCUMENT_HASH_REQUIRED" -> {
                // Show the NDA as it is now, and have them agree to it again.
                changed()
                loadAgreement()
                loadPdf(readAgain = false)
            }
            e.code == "ESIGN_CONSENT_OUTDATED" -> {
                _state.update {
                    it.agreeToConsent(false).copy(
                        notice = "The consent to electronic records and signatures has changed. The new wording is shown below: " +
                            "read it and agree again before you sign.",
                    )
                }
                loadConsent()
            }
            e.code == ErrorCode.VALIDATION_FAILED -> _state.update { it.copy(nameProblem = e.userMessage()) }
            requirements != null -> _state.update { it.copy(requirements = requirements) }
            else -> _state.update { it.copy(notice = e.offerMessage()) }
        }
        _state.update { it.copy(status = SendStatus.Editing) }
    }

    private companion object {
        const val NAME = "signedName"
    }
}

data class CopiesState(
    val copies: Loadable<List<SignedDocument>> = Loadable.Loading,
    val opening: String? = null,
    val problem: String? = null,
    val ready: ReadyFile? = null,
)

/** The buyer's signed copies of one listing's NDA. */
class SignedCopiesViewModel(
    private val listingId: String,
    private val api: ListingApi,
    private val save: suspend (name: String, bytes: ByteArray) -> File,
    person: Flow<String?>,
) : PersonalViewModel(person) {
    private val _state = MutableStateFlow(CopiesState())
    val state: StateFlow<CopiesState> = _state.asStateFlow()

    init {
        follow()
    }

    override fun reset(userId: String?) {
        _state.value = CopiesState()
        if (userId != null) refresh()
    }

    /** Reads the list, and again every 15 seconds while a PDF is being made. */
    fun refresh() {
        act {
            do {
                try {
                    val mine = api.signedDocuments()
                        .filter { it.kind == "nda" && it.role == OfferSide.Buyer && it.listingId.equals(listingId, true) }
                    _state.update { it.copy(copies = Loadable.Loaded(mine)) }
                } catch (e: ApiException) {
                    _state.update { if (it.copies is Loadable.Loaded) it else it.copy(copies = Loadable.Failed(e.userMessage())) }
                    return@act
                }
                val preparing = (_state.value.copies as? Loadable.Loaded)?.value.orEmpty().any { it.status == "preparing" }
                if (preparing) delay(15.seconds)
            } while (preparing)
        }
    }

    fun open(document: SignedDocument) {
        if (_state.value.opening != null) return
        _state.update { it.copy(opening = document.id, problem = null) }
        act {
            try {
                val bytes = api.signedDocument(document.id)
                val file = save(fileName(document.filename.ifEmpty { "NDA.pdf" }, "application/pdf", bytes), bytes)
                _state.update { it.copy(opening = null, ready = ReadyFile(file, "application/pdf")) }
            } catch (e: ApiException) {
                _state.update { it.copy(opening = null, problem = e.userMessage()) }
            }
        }
    }

    fun shown() = _state.update { it.copy(ready = null) }
}

/** "Signed Dec 21, 2026 · 48 KB". */
fun SignedDocument.detail(locale: Locale = Locale.getDefault(), zone: ZoneId = ZoneId.systemDefault()): String = listOfNotNull(
    "Signed ${DateWords(locale, zone).medium(signedAt)}",
    when (status) {
        "ready" -> sizeText(sizeBytes, locale)
        "preparing" -> "Preparing the PDF…"
        else -> null
    },
    if (status == "ready" && !auditRecorded) "no audit record (signed before records were kept)" else null,
).joinToString(" · ")

internal fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
