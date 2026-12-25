package com.productexit.app.feature.pages

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExposedDropdownMenuAnchorType
import androidx.compose.material3.ExposedDropdownMenu
import androidx.compose.material3.ExposedDropdownMenuBox
import androidx.compose.material3.ExposedDropdownMenuDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.BotCheckView
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle

/** "What is my SaaS worth?": a free estimate from a few numbers. */
@Composable
fun ValuationScreen(vm: ValuationViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val result = remember { BringIntoViewRequester() }
    /** The estimate already on screen, so that turning the phone doesn't scroll to it again. */
    var seen by remember { mutableStateOf(state.estimate) }
    LaunchedEffect(state.estimate) {
        if (state.estimate != null && state.estimate !== seen) result.bringIntoView()
        seen = state.estimate
    }
    FormPage("Valuation", state.hasEntries) { modifier ->
        FormColumn(modifier) {
            PageTitle(
                "What is my SaaS worth?",
                subtitle = "A free estimate from a few numbers. No sign-up, and nothing is saved unless you ask for the report.",
            )
            Form(vm, state)
            state.estimate?.let {
                Result(it.result, Modifier.bringIntoViewRequester(result))
                Report(vm, state.report)
            }
            Method()
        }
    }
}

private enum class Mark { Dollar, Percent, None }

private class FieldText(val label: String, val hint: String?, val mark: Mark, val keyboard: KeyboardType)

private val ValuationField.text: FieldText
    get() = when (this) {
        ValuationField.Mrr -> FieldText("Monthly recurring revenue (MRR)", null, Mark.Dollar, KeyboardType.Decimal)
        ValuationField.Ttm -> FieldText("Trailing 12-month revenue", "Optional if you entered MRR.", Mark.Dollar, KeyboardType.Decimal)
        // Number pads have no minus sign on some keyboards.
        ValuationField.Growth -> FieldText("12-month MRR growth", "Can be negative.", Mark.Percent, KeyboardType.Text)
        ValuationField.Churn ->
            FieldText("Monthly churn", "Share of MRR lost to cancellations each month.", Mark.Percent, KeyboardType.Decimal)
        ValuationField.Margin -> FieldText("Profit margin", "Can be negative.", Mark.Percent, KeyboardType.Text)
        ValuationField.AgeMonths -> FieldText("Business age (months)", null, Mark.None, KeyboardType.Number)
        ValuationField.OwnerHours -> FieldText("Owner hours per week", null, Mark.None, KeyboardType.Number)
        ValuationField.TopCustomer -> FieldText("Largest customer’s share of revenue", null, Mark.Percent, KeyboardType.Decimal)
    }

@Composable
private fun Form(vm: ValuationViewModel, state: ValuationState) {
    val focus = remember { ValuationField.entries.associateWith { FocusRequester() } }
    var tries by remember { mutableIntStateOf(0) }
    // After a try, to the first thing to fix.
    LaunchedEffect(tries) { if (tries > 0) state.firstProblem?.let { focus.getValue(it).requestFocus() } }
    PeCard {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            ValuationField.entries.forEach { field ->
                val text = field.text
                val problem = state.problems[field]
                OutlinedTextField(
                    state.draft[field], { vm.edit(field, it) }, Modifier.fillMaxWidth().focusRequester(focus.getValue(field)),
                    label = { Text(text.label) },
                    prefix = if (text.mark == Mark.Dollar) { { Text("$") } } else null,
                    suffix = if (text.mark == Mark.Percent) { { Text("%") } } else null,
                    singleLine = true,
                    isError = problem != null,
                    supportingText = (problem ?: text.hint)?.let { { Text(it) } },
                    keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, keyboardType = text.keyboard, imeAction = ImeAction.Next),
                )
            }
            CategoryPicker(state, vm::chooseCategory)
            CheckRow("My revenue is verified at the source (Stripe)", state.draft.revenueVerified, vm::setVerified)
            BotCheckView(vm.estimateCheck, LocalCore.current.siteUrl, { vm.retry(vm.estimateCheck) })
            ErrorText(state.notice)
            PeButton(
                "Estimate my value",
                {
                    vm.estimate()
                    tries++
                },
                busy = state.estimating,
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun CategoryPicker(state: ValuationState, onChoose: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val choices = listOf("" to "Not sure") + state.categories
    ExposedDropdownMenuBox(open, { open = it }) {
        OutlinedTextField(
            choices.firstOrNull { it.first == state.draft.category }?.second ?: state.draft.category, {},
            Modifier.fillMaxWidth().menuAnchor(ExposedDropdownMenuAnchorType.PrimaryNotEditable),
            readOnly = true,
            label = { Text("Category") },
            trailingIcon = { ExposedDropdownMenuDefaults.TrailingIcon(open) },
        )
        ExposedDropdownMenu(open, { open = false }) {
            choices.forEach { (category, label) ->
                DropdownMenuItem({ Text(label) }, {
                    open = false
                    onChoose(category)
                })
            }
        }
    }
}

@Composable
private fun CheckRow(label: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).toggleable(checked, role = Role.Checkbox, onValueChange = onChange),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Checkbox(checked, onCheckedChange = null)
        Text(label, Modifier.padding(start = 12.dp))
    }
}

@Composable
private fun Result(result: ValuationResult, modifier: Modifier) {
    PeCard(modifier) {
        Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Column(Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }) {
                Text("Estimated value", Modifier.semantics { heading() }, style = MaterialTheme.typography.titleMedium)
                Text(
                    "${ValuationText.dollars(result.lowCents)} to ${ValuationText.dollars(result.highCents)}",
                    style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold,
                )
                Quiet("Middle estimate ${ValuationText.dollars(result.midCents)}")
            }
            Fact("Multiple of annual revenue", ValuationText.multiple(result.multipleRevenue))
            Fact("Multiple of annual profit", result.multipleProfit?.let(ValuationText::multiple) ?: "n/a")
            SectionTitle("What moved the multiple most")
            if (result.factors.isEmpty()) {
                Quiet("Nothing stood out: your figures sit at the typical ${ValuationText.multiple(result.baseMultiple)} for this kind of business.")
            }
            result.factors.forEach { factor ->
                Row(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}, Arrangement.spacedBy(12.dp)) {
                    Text(factor.label, Modifier.weight(1f))
                    Text(
                        ValuationText.delta(factor.delta), fontWeight = FontWeight.Medium,
                        color = if (factor.delta >= 0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                    )
                }
            }
            Quiet("Starting from a typical ${ValuationText.multiple(result.baseMultiple)} annual revenue for the category. Model ${result.version}.")
        }
    }
}

@Composable
private fun Report(vm: ValuationViewModel, report: ReportForm) {
    PeCard {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            SectionTitle("Get the full report by email")
            if (report.sentTo != null) {
                SuccessText("Done. The report is on its way to ${report.sentTo}.")
            } else {
                EmailField("Email", report.email, vm::editEmail, report.problem, vm::sendReport)
                CheckRow("Send me occasional tips and product updates from Product Exit. Optional.", report.consent, vm::setConsent)
                BotCheckView(vm.reportCheck, LocalCore.current.siteUrl, { vm.retry(vm.reportCheck) })
                ErrorText(report.notice)
                PeButton("Email me the report", vm::sendReport, busy = report.sending)
                Quiet("We store your figures with your email so we can send it. Calculating without this never stores anything.")
            }
        }
    }
}

@Composable
private fun Method() {
    SectionTitle("How this works")
    Quiet(
        "Small SaaS businesses usually sell for a multiple of their annual recurring revenue. We start from a typical multiple for " +
            "your category, based on public small-business SaaS benchmarks until we have enough sales on Product Exit, then adjust it " +
            "for growth, churn, profit margin, age, how much of your time the business needs, how concentrated your customers are " +
            "and whether your revenue is verified. The low and high figures are a fixed spread around the middle.",
    )
    Text(
        "This is an estimate, not financial advice. What a buyer pays depends on the buyer and on diligence.",
        style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium,
    )
}
