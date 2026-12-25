package com.productexit.app.feature.inbox

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.FormColumn
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SubPage

/** Reports one message to Product Exit, with a reason and, if they like, a few words. Over the whole screen. */
@Composable
fun ReportDialog(
    report: ReportState,
    onReason: (ReportReason) -> Unit,
    onDetails: (String) -> Unit,
    onSubmit: () -> Unit,
    onClose: () -> Unit,
) {
    var asking by remember { mutableStateOf(false) }
    val leave = { if (report.hasChanges) asking = true else onClose() }
    Dialog(leave, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        SubPage("Report this message", onBack = leave) { modifier ->
            FormColumn(modifier) {
                Text("Our team will review it. The other person isn't told who reported them.")
                Surface(Modifier.fillMaxWidth(), MaterialTheme.shapes.medium, MaterialTheme.colorScheme.surfaceContainerHigh) {
                    Text(report.preview, Modifier.padding(12.dp), style = MaterialTheme.typography.bodyMedium)
                }
                Column(Modifier.selectableGroup()) {
                    SectionTitle("Reason")
                    ReportReason.entries.forEach { reason ->
                        val chosen = report.reason == reason
                        Row(
                            Modifier.fillMaxWidth().heightIn(min = 48.dp).selectable(chosen, role = Role.RadioButton) { onReason(reason) },
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            RadioButton(chosen, onClick = null)
                            Text(reason.label, Modifier.padding(start = 12.dp))
                        }
                    }
                    ErrorText(report.reasonProblem)
                }
                OutlinedTextField(
                    report.details, onDetails, Modifier.fillMaxWidth(),
                    label = { Text("Details (optional)") },
                    minLines = 3,
                    isError = report.detailsProblem != null,
                    supportingText = { Text(report.detailsProblem ?: "${report.detailsLeft} characters left") },
                )
                ErrorText(report.problem)
                PeButton("Report message", onSubmit, busy = report.working)
            }
        }
        if (asking) {
            ConfirmDialog(
                "Discard this report?", "What you wrote won't be kept.", "Discard",
                onConfirm = onClose, onDismiss = { asking = false }, danger = true, dismiss = "Keep editing",
            )
        }
    }
}
