package com.productexit.app.feature.account

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.formatMoney
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.ErrorCode
import com.productexit.app.core.net.WireJson
import com.productexit.app.core.net.code
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.feature.auth.length32
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import java.util.Locale
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** How someone buys. */
enum class BuyerType(val wire: String, val label: String) {
    Individual("individual", "Individual"),
    Company("company", "Company"),
    Fund("fund", "Fund"),
    SearchFund("search_fund", "Search fund"),
    ;

    companion object {
        /** Also for a type this version doesn't know, which goes back to the server unchanged. */
        fun label(wire: String): String? = when {
            wire.isEmpty() -> null
            else -> entries.firstOrNull { it.wire == wire }?.label ?: "Set on the website"
        }
    }
}

/** The categories and business models a buyer can say they buy, from the contract. */
object BuyerChoices {
    val categories = listOf(
        "agriculture", "construction", "developer_tools", "ecommerce", "education", "energy", "finance", "food_and_beverage",
        "government", "healthcare", "hospitality", "human_resources", "insurance", "legal", "logistics", "manufacturing",
        "marketing", "media", "nonprofit", "productivity", "professional_services", "real_estate", "retail", "security", "other",
    )
    val businessModels = listOf("subscription", "usage_based", "seat_based", "one_time", "none")

    /** "food_and_beverage" is "Food & beverage", as on the website. */
    fun category(wire: String): String =
        wire.replace("_and_", " & ").replace('_', ' ').replaceFirstChar { it.uppercase(Locale.ROOT) }

    fun model(wire: String): String = when (wire) {
        "subscription" -> "Subscription"
        "usage_based" -> "Usage-based"
        "seat_based" -> "Seat-based"
        "one_time" -> "One-time purchase"
        "none" -> "None (free)"
        else -> category(wire)
    }
}

/** The API's `BuyerProfile`, the owner's view. Budgets and MRR are always in US dollars. */
@Serializable
data class BuyerProfile(
    /** False until they first save one. */
    val saved: Boolean = false,
    val buyerType: String = "",
    val companyName: String = "",
    val about: String = "",
    val budgetMinCents: Long? = null,
    val budgetMaxCents: Long? = null,
    val categories: List<String> = emptyList(),
    val businessModels: List<String> = emptyList(),
    val minMrrCents: Long? = null,
    val maxMrrCents: Long? = null,
    val acquisitionsCount: Int? = null,
    val linkedinUrl: String = "",
    val websiteUrl: String = "",
    /** 0 to 100. */
    val completeness: Int = 0,
    val proof: ProofState,
    val openToInvitations: Boolean = true,
) {
    /** On the row in Account. */
    val label: String get() = if (saved) "$completeness% complete" else "Not set up"
}

/** What `PUT /api/v1/me/buyer-profile` replaces: the whole profile. */
@Serializable
data class BuyerProfileUpdate(
    val buyerType: String = "",
    val companyName: String = "",
    val about: String = "",
    val budgetMinCents: Long? = null,
    val budgetMaxCents: Long? = null,
    val categories: List<String> = emptyList(),
    val businessModels: List<String> = emptyList(),
    val minMrrCents: Long? = null,
    val maxMrrCents: Long? = null,
    val acquisitionsCount: Int? = null,
    val linkedinUrl: String = "",
    val websiteUrl: String = "",
    val openToInvitations: Boolean = true,
) {
    constructor(profile: BuyerProfile) : this(
        profile.buyerType, profile.companyName, profile.about, profile.budgetMinCents, profile.budgetMaxCents, profile.categories,
        profile.businessModels, profile.minMrrCents, profile.maxMrrCents, profile.acquisitionsCount, profile.linkedinUrl,
        profile.websiteUrl, profile.openToInvitations,
    )

    /** Every documented field: an empty amount is sent as null, not left out. */
    fun toJson(): JsonObject = buildJsonObject {
        put("buyerType", buyerType)
        put("companyName", companyName)
        put("about", about)
        put("budgetMinCents", budgetMinCents)
        put("budgetMaxCents", budgetMaxCents)
        put("currency", "USD")
        put("categories", JsonArray(categories.map(::JsonPrimitive)))
        put("businessModels", JsonArray(businessModels.map(::JsonPrimitive)))
        put("minMrrCents", minMrrCents)
        put("maxMrrCents", maxMrrCents)
        put("acquisitionsCount", acquisitionsCount)
        put("linkedinUrl", linkedinUrl)
        put("websiteUrl", websiteUrl)
        put("openToInvitations", openToInvitations)
    }
}

/** In the order they appear. */
enum class BuyerField {
    BuyerType, CompanyName, About, BudgetMin, BudgetMax, MinMrr, MaxMrr, Categories, BusinessModels, Acquisitions,
    Linkedin, Website, OpenToInvitations,
}

/** What is on screen, as typed. */
@Serializable
data class BuyerForm(
    val buyerType: String = "",
    val companyName: String = "",
    val about: String = "",
    val budgetMin: String = "",
    val budgetMax: String = "",
    val minMrr: String = "",
    val maxMrr: String = "",
    val categories: List<String> = emptyList(),
    val businessModels: List<String> = emptyList(),
    /** A whole number. */
    val acquisitions: String = "",
    val linkedin: String = "",
    val website: String = "",
    val openToInvitations: Boolean = true,
) {
    constructor(profile: BuyerProfileUpdate) : this(
        profile.buyerType, profile.companyName, profile.about, DollarAmount.text(profile.budgetMinCents),
        DollarAmount.text(profile.budgetMaxCents), DollarAmount.text(profile.minMrrCents), DollarAmount.text(profile.maxMrrCents),
        profile.categories, profile.businessModels, profile.acquisitionsCount?.toString().orEmpty(), profile.linkedinUrl,
        profile.websiteUrl, profile.openToInvitations,
    )

    /** As it would be sent. An amount that isn't one is null here: check first. */
    fun toUpdate() = BuyerProfileUpdate(
        buyerType, companyName.trim(), about.trim(), DollarAmount.cents(budgetMin), DollarAmount.cents(budgetMax), categories,
        businessModels, DollarAmount.cents(minMrr), DollarAmount.cents(maxMrr), acquisitions.trim().toIntOrNull(), linkedin.trim(),
        website.trim(), openToInvitations,
    )

    /** This, with [field] as [other] has it. */
    fun with(field: BuyerField, other: BuyerForm): BuyerForm = when (field) {
        BuyerField.BuyerType -> copy(buyerType = other.buyerType)
        BuyerField.CompanyName -> copy(companyName = other.companyName)
        BuyerField.About -> copy(about = other.about)
        BuyerField.BudgetMin -> copy(budgetMin = other.budgetMin)
        BuyerField.BudgetMax -> copy(budgetMax = other.budgetMax)
        BuyerField.MinMrr -> copy(minMrr = other.minMrr)
        BuyerField.MaxMrr -> copy(maxMrr = other.maxMrr)
        BuyerField.Categories -> copy(categories = other.categories)
        BuyerField.BusinessModels -> copy(businessModels = other.businessModels)
        BuyerField.Acquisitions -> copy(acquisitions = other.acquisitions)
        BuyerField.Linkedin -> copy(linkedin = other.linkedin)
        BuyerField.Website -> copy(website = other.website)
        BuyerField.OpenToInvitations -> copy(openToInvitations = other.openToInvitations)
    }

    /** What differs from [saved], which is what the server has. */
    fun edited(saved: BuyerProfileUpdate): Set<BuyerField> {
        val now = toUpdate()
        return BuyerField.entries.filterTo(mutableSetOf()) { field ->
            when (field) {
                BuyerField.BuyerType -> now.buyerType != saved.buyerType
                BuyerField.CompanyName -> now.companyName != saved.companyName
                BuyerField.About -> now.about != saved.about
                // Typed but not an amount yet is a change too.
                BuyerField.BudgetMin -> now.budgetMinCents != saved.budgetMinCents || isNotAmount(budgetMin)
                BuyerField.BudgetMax -> now.budgetMaxCents != saved.budgetMaxCents || isNotAmount(budgetMax)
                BuyerField.MinMrr -> now.minMrrCents != saved.minMrrCents || isNotAmount(minMrr)
                BuyerField.MaxMrr -> now.maxMrrCents != saved.maxMrrCents || isNotAmount(maxMrr)
                BuyerField.Categories -> now.categories.toSet() != saved.categories.toSet()
                BuyerField.BusinessModels -> now.businessModels.toSet() != saved.businessModels.toSet()
                BuyerField.Acquisitions ->
                    now.acquisitionsCount != saved.acquisitionsCount || (acquisitions.isNotBlank() && now.acquisitionsCount == null)
                BuyerField.Linkedin -> now.linkedinUrl != saved.linkedinUrl
                BuyerField.Website -> now.websiteUrl != saved.websiteUrl
                BuyerField.OpenToInvitations -> now.openToInvitations != saved.openToInvitations
            }
        }
    }

    private fun isNotAmount(text: String) = DollarAmount.parse(text) == DollarAmount.Parsed.Invalid
}

data class BuyerProfileUiState(
    /** The form shows once what the server has is known. */
    val loading: Loadable<Unit> = Loadable.Loading,
    val form: BuyerForm = BuyerForm(),
    /** What the server has, as far as this knows. */
    val original: BuyerProfileUpdate = BuyerProfileUpdate(),
    val completeness: Int = 0,
    val proof: ProofState = ProofState(),
    val problems: Map<BuyerField, String> = emptyMap(),
    val notice: String? = null,
    val busy: Boolean = false,
    /** What is on screen is what the server has, since the last save. */
    val saved: Boolean = false,
    /** How many saves have failed. */
    val attempt: Int = 0,
) {
    val edited: Set<BuyerField> get() = form.edited(original)
    val hasChanges: Boolean get() = edited.isNotEmpty()
    val firstProblem get() = BuyerField.entries.firstOrNull { it in problems }

    /** The saved maximum budget, as the website says it. Null when none is saved. */
    val budgetSellersSee: String? get() = original.budgetMaxCents?.let {
        "Budget up to ${formatMoney(it, "USD", Locale.US)} is what sellers see."
    }
}

/**
 * What a buyer says about how they buy, which sellers see when they offer, bid or sign an NDA. Saved with one PUT of
 * the whole profile, so what they didn't change goes back as the server has it now.
 */
class BuyerProfileViewModel(private val account: AccountApi, private val saved: SavedStateHandle) : ViewModel() {
    var state by mutableStateOf(
        BuyerProfileUiState(form = saved.read(FORM) ?: BuyerForm(), original = saved.read(ORIGINAL) ?: BuyerProfileUpdate()),
    )
        private set

    private var isLoading = false

    /** Also picks up what changed on the website, such as a reviewed statement. What they have begun to change stays. */
    fun load() {
        if (isLoading || state.busy) return
        isLoading = true
        if (state.loading is Loadable.Failed) state = state.copy(loading = Loadable.Loading)
        viewModelScope.launch {
            try {
                val latest = account.buyerProfile()
                if (!state.busy) rebase(latest, keeping = state.edited)
            } catch (e: ApiException) {
                if (state.loading !is Loadable.Loaded) state = state.copy(loading = Loadable.Failed(e.userMessage()))
            } finally {
                isLoading = false
            }
        }
    }

    fun edit(field: BuyerField, change: BuyerForm.() -> BuyerForm) {
        val form = state.form.change()
        if (form == state.form) return
        state = state.copy(form = form, problems = state.problems - field, saved = false)
        remember()
    }

    fun toggleCategory(wire: String) = edit(BuyerField.Categories) { copy(categories = categories.toggled(wire)) }
    fun toggleModel(wire: String) = edit(BuyerField.BusinessModels) { copy(businessModels = businessModels.toggled(wire)) }

    fun save() {
        if (state.busy) return
        val problems = check(state.form)
        state = state.copy(notice = null, saved = false, problems = problems)
        if (problems.isNotEmpty()) {
            state = state.copy(attempt = state.attempt + 1)
            return
        }
        state = state.copy(busy = true)
        viewModelScope.launch {
            val edited = state.edited
            val typed = state.form
            try {
                val latest = send(edited, typed)
                // What they typed while it was saving stays.
                rebase(latest, keeping = state.form.edited(typed.toUpdate()))
                state = state.copy(busy = false, saved = !state.hasChanges)
            } catch (e: ApiException) {
                state = failed(e, edited).copy(busy = false, attempt = state.attempt + 1)
            }
        }
    }

    private suspend fun send(edited: Set<BuyerField>, typed: BuyerForm): BuyerProfile {
        // What they didn't change goes back as the server has it, which may be newer than here.
        val now = BuyerProfileUpdate(account.buyerProfile())
        val update = merge(now, state.original, typed.toUpdate(), edited)
        return try {
            account.save(update)
        } catch (e: ApiException) {
            if (!e.mayHaveWorked) throw e
            val latest = try {
                account.buyerProfile()
            } catch (_: ApiException) {
                throw e
            }
            if (same(BuyerProfileUpdate(latest), update)) latest else throw e
        }
    }

    private fun failed(e: ApiException, edited: Set<BuyerField>): BuyerProfileUiState {
        val message = e.userMessage()
        val texts = edited.filter { it == BuyerField.CompanyName || it == BuyerField.About }
        val field = when (e.code) {
            ErrorCode.VALIDATION_FAILED -> fieldFor(message)
            "OBJECTIONABLE_CONTENT" -> texts.singleOrNull() // the server doesn't say which words it means
            else -> null
        }
        return if (field == null) state.copy(notice = message) else state.copy(problems = state.problems + (field to message))
    }

    /** Takes what the server has as the start. Fields in [keeping] stay as they are on screen. */
    private fun rebase(profile: BuyerProfile, keeping: Set<BuyerField>) {
        val original = BuyerProfileUpdate(profile)
        state = state.copy(
            loading = Loadable.Loaded(Unit),
            original = original,
            form = keeping.fold(BuyerForm(original)) { form, field -> form.with(field, state.form) },
            completeness = profile.completeness,
            proof = profile.proof,
        )
        remember()
    }

    private fun remember() {
        saved.write(FORM, state.form)
        saved.write(ORIGINAL, state.original)
    }

    companion object {
        private const val FORM = "form"
        private const val ORIGINAL = "original"

        /** The server's own US-dollar ceiling for each amount. */
        private const val MAX_CENTS = 100_000_000L * 100

        /** The start of each message the server gives for one field (`service/buyer.go`), and that field. */
        internal val serverMessages = listOf(
            "Choose whether you buy" to BuyerField.BuyerType, "Company name" to BuyerField.CompanyName, "About" to BuyerField.About,
            "Budget" to BuyerField.BudgetMin, "MRR" to BuyerField.MinMrr, "Acquisitions" to BuyerField.Acquisitions,
            "Use a LinkedIn link" to BuyerField.Linkedin, "Website" to BuyerField.Website,
        )

        internal fun fieldFor(message: String): BuyerField? = serverMessages.firstOrNull { message.startsWith(it.first) }?.second

        internal fun check(form: BuyerForm): Map<BuyerField, String> = buildMap {
            if (form.buyerType.isEmpty()) put(BuyerField.BuyerType, "Choose the kind of buyer you are.")
            if (form.companyName.trim().length32 > 120) put(BuyerField.CompanyName, "Use at most 120 characters.")
            if (form.about.trim().length32 > 2000) put(BuyerField.About, "Use at most 2,000 characters.")
            fun amount(field: BuyerField, text: String): Long? = when (val parsed = DollarAmount.parse(text)) {
                DollarAmount.Parsed.Empty -> null
                DollarAmount.Parsed.Invalid -> null.also { put(field, "Enter an amount in US dollars, like 250,000.") }
                is DollarAmount.Parsed.Cents -> parsed.value.takeIf { it <= MAX_CENTS }
                    ?: null.also { put(field, "The most is $${DollarAmount.text(MAX_CENTS)}.") }
            }
            fun range(low: BuyerField, lowText: String, high: BuyerField, highText: String, what: String) {
                val from = amount(low, lowText)
                val to = amount(high, highText)
                if (from != null && to != null && from > to) put(low, "The minimum $what can't be higher than the maximum.")
            }
            range(BuyerField.BudgetMin, form.budgetMin, BuyerField.BudgetMax, form.budgetMax, "budget")
            range(BuyerField.MinMrr, form.minMrr, BuyerField.MaxMrr, form.maxMrr, "MRR")
            val count = form.acquisitions.trim()
            if (count.isNotEmpty() && count.toIntOrNull()?.let { it in 0..1000 } != true) {
                put(BuyerField.Acquisitions, "Enter a whole number from 0 to 1,000.")
            }
        }

        /** [server] with their changes: [mine] in the [edited] fields. In a list, only what they added and removed. */
        internal fun merge(
            server: BuyerProfileUpdate, original: BuyerProfileUpdate, mine: BuyerProfileUpdate, edited: Set<BuyerField>,
        ) = edited.fold(server) { update, field ->
            when (field) {
                BuyerField.BuyerType -> update.copy(buyerType = mine.buyerType)
                BuyerField.CompanyName -> update.copy(companyName = mine.companyName)
                BuyerField.About -> update.copy(about = mine.about)
                BuyerField.BudgetMin -> update.copy(budgetMinCents = mine.budgetMinCents)
                BuyerField.BudgetMax -> update.copy(budgetMaxCents = mine.budgetMaxCents)
                BuyerField.MinMrr -> update.copy(minMrrCents = mine.minMrrCents)
                BuyerField.MaxMrr -> update.copy(maxMrrCents = mine.maxMrrCents)
                BuyerField.Categories -> update.copy(categories = merged(update.categories, original.categories, mine.categories))
                BuyerField.BusinessModels ->
                    update.copy(businessModels = merged(update.businessModels, original.businessModels, mine.businessModels))
                BuyerField.Acquisitions -> update.copy(acquisitionsCount = mine.acquisitionsCount)
                BuyerField.Linkedin -> update.copy(linkedinUrl = mine.linkedinUrl)
                BuyerField.Website -> update.copy(websiteUrl = mine.websiteUrl)
                BuyerField.OpenToInvitations -> update.copy(openToInvitations = mine.openToInvitations)
            }
        }

        private fun merged(server: List<String>, original: List<String>, mine: List<String>): List<String> {
            val kept = server - (original.toSet() - mine.toSet())
            return kept + mine.filter { it !in original && it !in kept }
        }

        /** Whether the server holds what was sent, give or take the order of a list and how it tidies a link. */
        internal fun same(one: BuyerProfileUpdate, other: BuyerProfileUpdate): Boolean = tidied(one) == tidied(other)

        private fun tidied(update: BuyerProfileUpdate) = update.copy(
            categories = update.categories.sorted(), businessModels = update.businessModels.sorted(),
            linkedinUrl = looseLink(update.linkedinUrl), websiteUrl = looseLink(update.websiteUrl),
        )

        /** The server adds `https://` and lower-cases the host. */
        private fun looseLink(link: String) =
            link.trim().lowercase(Locale.ROOT).removePrefix("https://").removePrefix("http://").substringBefore('#').trimEnd('/')

        private fun List<String>.toggled(item: String) = if (item in this) this - item else this + item
    }
}

/** What they typed, for after the system has closed the app. Never anything secret. */
internal inline fun <reified T> SavedStateHandle.write(key: String, value: T) = set(key, WireJson.encodeToString(value))
internal inline fun <reified T> SavedStateHandle.read(key: String): T? = get<String>(key)?.let { WireJson.decodeFromString<T>(it) }
