package com.productexit.app.feature.common

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.SubcomposeAsyncImage

/** The web's card: a hairline border and no shadow. */
@Composable
fun PeCard(modifier: Modifier = Modifier, onClick: (() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit) {
    val shape = RoundedCornerShape(16.dp)
    val border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant)
    val body: @Composable () -> Unit = { Column(Modifier.fillMaxWidth().padding(20.dp), content = content) }
    if (onClick == null) {
        Surface(modifier.fillMaxWidth(), shape, MaterialTheme.colorScheme.surface, border = border, content = body)
    } else {
        Surface(onClick, modifier.fillMaxWidth(), shape = shape, color = MaterialTheme.colorScheme.surface, border = border, content = body)
    }
}

/** What a colour means. The text always says it too. */
enum class Tone { Neutral, Brand, Amber, Ink, Good, Bad }

@Composable
fun Tone.colors(): Pair<Color, Color> = with(MaterialTheme.colorScheme) {
    when (this@colors) {
        Tone.Neutral -> surfaceContainerHighest to onSurfaceVariant
        Tone.Brand -> primaryContainer to onPrimaryContainer
        Tone.Amber -> tertiaryContainer to onTertiaryContainer
        Tone.Ink -> inverseSurface to inverseOnSurface
        Tone.Good -> Color(0xFFD8F5E8) to Color(0xFF04543C)
        Tone.Bad -> errorContainer to onErrorContainer
    }
}

@Composable
fun Badge(text: String, tone: Tone = Tone.Neutral, modifier: Modifier = Modifier) {
    val (background, foreground) = tone.colors()
    Surface(modifier, RoundedCornerShape(6.dp), background, foreground) {
        Text(text, Modifier.padding(horizontal = 8.dp, vertical = 3.dp), style = MaterialTheme.typography.labelMedium)
    }
}

/** Something to know, in the page: a notice, or what stands in the way. */
@Composable
fun Banner(
    text: String,
    modifier: Modifier = Modifier,
    tone: Tone = Tone.Neutral,
    title: String? = null,
    action: Action? = null,
) {
    val (background, foreground) = tone.colors()
    Surface(modifier.fillMaxWidth(), RoundedCornerShape(12.dp), background, foreground) {
        Column(Modifier.padding(16.dp)) {
            if (title != null) Text(title, style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(bottom = 4.dp))
            Text(text, style = MaterialTheme.typography.bodyMedium)
            if (action != null) {
                TextButton(action.onClick, Modifier.heightIn(min = 48.dp), colors = ButtonDefaults.textButtonColors(contentColor = foreground)) {
                    Text(action.label, fontWeight = FontWeight.Bold)
                }
            }
        }
    }
}

/** Under a form. Read out by TalkBack when it appears. */
@Composable
fun ErrorText(error: String?, modifier: Modifier = Modifier) {
    if (error == null) return
    Text(
        error,
        color = MaterialTheme.colorScheme.error,
        style = MaterialTheme.typography.bodyMedium,
        modifier = modifier.padding(top = 12.dp).semantics { liveRegion = LiveRegionMode.Polite },
    )
}

/** A failure beside content that is still there. */
@Composable
fun InlineError(text: String, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite }, horizontalAlignment = Alignment.CenterHorizontally) {
        Text(text, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
        TextButton(onRetry, Modifier.heightIn(min = 48.dp)) { Text("Try again") }
    }
}

enum class ButtonKind { Primary, Outline, Danger }

/** A page's or form's main button: full width, and it can't be pressed twice while [busy]. */
@Composable
fun PeButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    kind: ButtonKind = ButtonKind.Primary,
    busy: Boolean = false,
    enabled: Boolean = true,
) {
    val size = modifier.fillMaxWidth().heightIn(min = 50.dp)
    val shape = RoundedCornerShape(10.dp)
    val content: @Composable () -> Unit = {
        if (busy) {
            CircularProgressIndicator(
                Modifier.size(20.dp).semantics { contentDescription = "Please wait" },
                strokeWidth = 2.dp,
                color = LocalContentColor.current,
            )
        } else {
            Text(label)
        }
    }
    when (kind) {
        ButtonKind.Primary -> Button(onClick, size, enabled && !busy, shape) { content() }
        ButtonKind.Outline -> OutlinedButton(onClick, size, enabled && !busy, shape) { content() }
        ButtonKind.Danger -> OutlinedButton(
            onClick, size, enabled && !busy, shape,
            colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
        ) { content() }
    }
}

@Composable
fun SectionTitle(text: String, modifier: Modifier = Modifier) {
    Text(
        text,
        modifier.semantics { heading() },
        style = MaterialTheme.typography.titleMedium,
        fontWeight = FontWeight.Bold,
    )
}

/** A row that opens another page, as in Settings. */
@Composable
fun NavRow(
    title: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    detail: String? = null,
    icon: ImageVector? = null,
    danger: Boolean = false,
) {
    val color = if (danger) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface
    Surface(onClick, modifier.fillMaxWidth(), color = Color.Transparent) {
        ListItem(
            supportingContent = detail?.let { { Text(it) } },
            leadingContent = icon?.let { { Icon(it, contentDescription = null) } },
            trailingContent = { Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, contentDescription = null) },
            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        ) { Text(title, color = color) }
    }
}

/** Scrolls, keeps clear of the keyboard, and stays readable on a tablet. */
@Composable
fun FormColumn(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Box(modifier.imePadding().verticalScroll(rememberScrollState()), contentAlignment = Alignment.TopCenter) {
        Column(
            Modifier.widthIn(max = 640.dp).fillMaxWidth().padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
            content = content,
        )
    }
}

@Composable
fun ConfirmDialog(
    title: String,
    text: String,
    confirm: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
    danger: Boolean = false,
    dismiss: String = "Cancel",
) = AlertDialog(
    onDismissRequest = onDismiss,
    title = { Text(title) },
    text = { Text(text, Modifier.verticalScroll(rememberScrollState())) },
    confirmButton = {
        TextButton(onConfirm) { Text(confirm, color = if (danger) MaterialTheme.colorScheme.error else Color.Unspecified) }
    },
    dismissButton = { TextButton(onDismiss) { Text(dismiss) } },
)

/** A person's photo, or their initials. Decorative: put the name beside it. */
@Composable
fun Avatar(name: String, url: String?, size: Dp = 40.dp, modifier: Modifier = Modifier) {
    Box(modifier.size(size).clip(CircleShape).clearAndSetSemantics {}) {
        RemoteImage(url, null, Modifier.size(size)) { Initials(name, size, CircleShape) }
    }
}

/** A product's logo, or its first letter. Decorative. */
@Composable
fun ProductLogo(name: String, url: String?, size: Dp = 44.dp, modifier: Modifier = Modifier) {
    val shape = RoundedCornerShape(10.dp)
    Box(modifier.size(size).clip(shape).clearAndSetSemantics {}) {
        RemoteImage(url, null, Modifier.size(size)) { Initials(name.take(1), size, shape) }
    }
}

@Composable
private fun Initials(name: String, size: Dp, shape: androidx.compose.ui.graphics.Shape) {
    Surface(Modifier.size(size), shape, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer) {
        Box(contentAlignment = Alignment.Center) {
            Text(initials(name), fontWeight = FontWeight.Bold, fontSize = (size.value * 0.36f).sp, maxLines = 1)
        }
    }
}

internal fun initials(name: String): String =
    name.split(' ').filter { it.isNotBlank() }.take(2).joinToString("") { it.take(1) }.uppercase()

/** An image from an address, with [fallback] while there is none. Pass the address through `Core.imageUrl`. */
@Composable
fun RemoteImage(
    url: String?,
    description: String?,
    modifier: Modifier = Modifier,
    contentScale: ContentScale = ContentScale.Crop,
    fallback: @Composable () -> Unit,
) {
    if (url == null) return fallback()
    SubcomposeAsyncImage(url, description, modifier, contentScale = contentScale, loading = { fallback() }, error = { fallback() })
}
