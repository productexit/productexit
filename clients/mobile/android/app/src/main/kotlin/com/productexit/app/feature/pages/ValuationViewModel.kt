package com.productexit.app.feature.pages

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.Access
import com.productexit.app.core.net.ApiClient
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.feature.common.BotCheck
import com.productexit.app.feature.common.BotCheckAction
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

/** What was estimated, and from what. The report is about these inputs, even once the form has changed. */
data class Estimate(val inputs: ValuationInputs, val result: ValuationResult)

/** The report by email, under an estimate. */
data class ReportForm(
    val email: String = "",
    val consent: Boolean = false,
    /** What is wrong with the address. */
    val problem: String? = null,
    /** Why it wasn't sent. */
    val notice: String? = null,
    val sending: Boolean = false,
    /** Where it went, once it has. */
    val sentTo: String? = null,
)

data class ValuationState(
    val draft: ValuationDraft = ValuationDraft(),
    val problems: Map<ValuationField, String> = emptyMap(),
    /** Why the server gave no estimate. */
    val notice: String? = null,
    val estimating: Boolean = false,
    val estimate: Estimate? = null,
    val report: ReportForm = ReportForm(),
    /** API name and label. Empty until loaded, or when they couldn't be: "Not sure" is always there. */
    val categories: List<Pair<String, String>> = emptyList(),
) {
    /** The first field to fix, to go to. */
    val firstProblem: ValuationField? get() = ValuationField.entries.firstOrNull { it in problems }
    val hasEntries: Boolean get() = draft.hasEntries || (report.sentTo == null && report.email.isNotEmpty())
}

/** The free calculator, and the report emailed on request. Works signed out. Nothing is stored unless they ask for the report. */
class ValuationViewModel(
    private val api: ApiClient,
    session: SessionRepository,
    private val saved: SavedStateHandle,
    botCheckKey: suspend () -> String?,
) : ViewModel() {
    val estimateCheck = BotCheck(BotCheckAction.Valuation, botCheckKey)
    val reportCheck = BotCheck(BotCheckAction.ValuationReport, botCheckKey)
    private val _state = MutableStateFlow(restored())
    val state: StateFlow<ValuationState> = _state.asStateFlow()

    /** Goes up when the person who typed this leaves. */
    private var turn = 0

    init {
        forgetWhenPersonLeaves(session, saved) {
            turn++
            keep(ValuationDraft())
            keep(ReportForm())
            _state.update { ValuationState(categories = it.categories) }
        }
        viewModelScope.launch { loadCategories() }
    }

    fun edit(field: ValuationField, text: String) = _state.update {
        it.copy(draft = it.draft.with(field, text).also(::keep), problems = it.problems - field)
    }

    fun chooseCategory(category: String) = _state.update { it.copy(draft = it.draft.copy(category = category).also(::keep)) }
    fun setVerified(verified: Boolean) = _state.update { it.copy(draft = it.draft.copy(revenueVerified = verified).also(::keep)) }
    fun editEmail(email: String) = editReport { it.copy(email = email, problem = null).also(::keep) }
    fun setConsent(consent: Boolean) = editReport { it.copy(consent = consent).also(::keep) }

    fun estimate() {
        viewModelScope.launch { estimateNow() }
    }

    fun sendReport() {
        viewModelScope.launch { sendReportNow() }
    }

    fun retry(check: BotCheck) {
        viewModelScope.launch { check.load() }
    }

    @Serializable
    private class CategoriesReply(val categories: List<Item>) {
        @Serializable
        class Item(val category: String, val label: String)
    }

    suspend fun loadCategories() {
        try {
            val answer = api.get<CategoriesReply>("/api/v1/categories", access = Access.Public)
            _state.update { now -> now.copy(categories = answer.categories.map { it.category to it.label }) }
        } catch (_: ApiException) {
            // "Not sure" is enough for an estimate.
        }
    }

    /** The inputs, flat, with the bot check's token. */
    @Serializable
    private class EstimateBody(
        val ttmRevenueCents: Long,
        val mrrCents: Long,
        val growthBps: Long,
        val monthlyChurnBps: Long,
        val profitMarginBps: Long,
        val ageMonths: Int,
        val ownerHoursPerWeek: Int,
        val topCustomerShareBps: Long,
        val category: String,
        val revenueVerified: Boolean,
        val turnstileToken: String?,
    ) {
        constructor(from: ValuationInputs, token: String?) : this(
            from.ttmRevenueCents, from.mrrCents, from.growthBps, from.monthlyChurnBps, from.profitMarginBps, from.ageMonths,
            from.ownerHoursPerWeek, from.topCustomerShareBps, from.category, from.revenueVerified, token,
        )
    }

    @Serializable
    private class EstimateReply(val result: ValuationResult)

    /** @return whether there is a new estimate to show. */
    suspend fun estimateNow(): Boolean {
        if (_state.value.estimating) return false
        val draft = _state.value.draft
        _state.update { it.copy(problems = draft.problems(), notice = null) }
        val inputs = draft.inputs() ?: return false
        if (!estimateCheck.allowsSubmit()) return false
        val mine = turn
        _state.update { it.copy(estimating = true) }
        try {
            val body = EstimateBody(inputs, estimateCheck.token)
            val result = api.post<EstimateBody, EstimateReply>("/api/v1/valuation", body, Access.Public).result
            if (mine != turn) return false
            _state.update {
                val sameInputs = it.estimate?.inputs == inputs
                it.copy(
                    estimate = Estimate(inputs, result),
                    // A report sent for other figures says nothing about these.
                    report = if (sameInputs) it.report else it.report.copy(problem = null, notice = null, sentTo = null),
                )
            }
            return true
        } catch (e: ApiException) {
            if (mine == turn) _state.update { it.copy(notice = e.userMessage()) }
            return false
        } finally {
            estimateCheck.reset() // A token works once.
            if (mine == turn) _state.update { it.copy(estimating = false) }
        }
    }

    @Serializable
    private class ReportBody(val email: String, val consentMarketing: Boolean, val inputs: ValuationInputs, val turnstileToken: String?)

    /** Emails the report on the last estimate. The only call that stores their figures. */
    suspend fun sendReportNow() {
        val now = _state.value
        val estimate = now.estimate ?: return
        if (now.report.sending) return
        val email = EmailText.cleaned(now.report.email)
        val problem = EmailText.problem(email)
        editReport { it.copy(problem = problem, notice = null) }
        if (problem != null || !reportCheck.allowsSubmit()) return
        val mine = turn
        editReport { it.copy(sending = true) }
        try {
            val body = ReportBody(email, now.report.consent, estimate.inputs, reportCheck.token)
            api.call("POST", "/api/v1/valuation/report", body, Access.Public)
            if (mine != turn) return
            editReport { it.copy(sentTo = email) }
        } catch (e: ApiException) {
            if (mine != turn) return
            editReport {
                when {
                    e.isAboutInput -> it.copy(problem = e.userMessage())
                    e.mayHaveWorked -> it.copy(notice = UNCONFIRMED)
                    else -> it.copy(notice = e.userMessage())
                }
            }
        } finally {
            reportCheck.reset()
            if (mine == turn) editReport { it.copy(sending = false) }
        }
    }

    private fun editReport(change: (ReportForm) -> ReportForm) = _state.update { it.copy(report = change(it.report)) }

    // What they typed survives the process ending.

    private fun keep(draft: ValuationDraft) {
        ValuationField.entries.forEach { saved[it.name] = draft[it] }
        saved[CATEGORY] = draft.category
        saved[VERIFIED] = draft.revenueVerified
    }

    private fun keep(report: ReportForm) {
        saved[EMAIL] = report.email
        saved[CONSENT] = report.consent
    }

    private fun restored() = ValuationState(
        draft = ValuationDraft(
            ValuationField.entries.associateWith { saved.get<String>(it.name).orEmpty() }.filterValues { it.isNotEmpty() },
            saved.get<String>(CATEGORY).orEmpty(),
            saved[VERIFIED] ?: false,
        ),
        report = ReportForm(saved.get<String>(EMAIL).orEmpty(), saved[CONSENT] ?: false),
    )

    companion object {
        const val UNCONFIRMED = "We can't tell whether the report was sent. Check your inbox before you try again."
        private const val CATEGORY = "category"
        private const val VERIFIED = "verified"
        private const val EMAIL = "email"
        private const val CONSENT = "consent"
    }
}
