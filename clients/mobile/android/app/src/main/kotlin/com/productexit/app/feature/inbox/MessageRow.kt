package com.productexit.app.feature.inbox

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.Flag
import androidx.compose.material.icons.rounded.PictureAsPdf
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.isTraversalGroup
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.productexit.app.core.net.ApiException
import com.productexit.app.feature.common.MarkdownText

/** The pictures of one conversation, kept while it is open so that scrolling back doesn't fetch them again. */
class Thumbnails(private val fetch: suspend (MessageAttachment) -> ByteArray) {
    private val loaded = mutableMapOf<String, ImageBitmap>()

    fun get(attachment: MessageAttachment): ImageBitmap? = loaded[attachment.id]

    /** Null when it can't be fetched or shown. */
    suspend fun load(attachment: MessageAttachment): ImageBitmap? = try {
        thumbnail(fetch(attachment))?.asImageBitmap()?.also { loaded[attachment.id] = it }
    } catch (_: ApiException) {
        null
    }
}

/** One message: its markdown, its files, and on others' messages Like and Report. */
@Composable
fun MessageRow(
    message: ChatMessage,
    mine: Boolean,
    sender: String,
    canLike: Boolean,
    canReport: Boolean,
    liking: Boolean,
    opening: String?,
    thumbnails: Thumbnails,
    onLike: () -> Unit,
    onReport: () -> Unit,
    onOpen: (MessageAttachment) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    Box(Modifier.fillMaxWidth(), if (mine) Alignment.CenterEnd else Alignment.CenterStart) {
        Surface(
            Modifier.padding(start = if (mine) 40.dp else 0.dp, end = if (mine) 0.dp else 40.dp).semantics {
                isTraversalGroup = true
                contentDescription = "Message from ${if (mine) "you" else sender}"
            },
            shape = RoundedCornerShape(16.dp),
            color = if (mine) colors.primaryContainer else colors.surface,
            contentColor = if (mine) colors.onPrimaryContainer else colors.onSurface,
            border = if (mine) null else BorderStroke(1.dp, colors.outlineVariant),
        ) {
            Column(Modifier.padding(horizontal = 14.dp, vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(if (mine) "You" else sender, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.Bold)
                if (message.removed) {
                    Text(message.body, fontStyle = FontStyle.Italic)
                } else if (message.body.isNotEmpty()) {
                    MarkdownText(message.body)
                }
                message.attachments.forEach { Attachment(it, opening == it.id, thumbnails) { onOpen(it) } }
                Footer(message, mine, canLike, canReport, liking, onLike, onReport)
            }
        }
    }
}

@Composable
private fun Footer(
    message: ChatMessage,
    mine: Boolean,
    canLike: Boolean,
    canReport: Boolean,
    liking: Boolean,
    onLike: () -> Unit,
    onReport: () -> Unit,
) {
    val style = MaterialTheme.typography.bodySmall
    val likes = if (message.likeCount == 1) "1 like" else "${message.likeCount} likes"
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), itemVerticalAlignment = Alignment.CenterVertically) {
        Text(messageTime(message.createdAt), style = style)
        if (canLike) {
            TextButton(
                onLike,
                Modifier.heightIn(min = 48.dp).semantics {
                    contentDescription = if (message.likedByMe) "Unlike" else "Like"
                    stateDescription = likes
                    selected = message.likedByMe
                },
                enabled = !liking,
                colors = ButtonDefaults.textButtonColors(
                    contentColor = if (message.likedByMe) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                ),
            ) {
                Icon(if (message.likedByMe) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder, null, Modifier.size(18.dp))
                Text(if (message.likeCount > 0) "${message.likeCount}" else "Like", Modifier.padding(start = 6.dp), style = style)
            }
        } else if (message.likeCount > 0) {
            Row(Modifier.clearAndSetSemantics { contentDescription = likes }, verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Rounded.Favorite, null, Modifier.size(16.dp))
                Text("${message.likeCount}", Modifier.padding(start = 4.dp), style = style)
            }
        }
        if (canReport) {
            TextButton(
                onReport, Modifier.heightIn(min = 48.dp),
                colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.onSurfaceVariant),
            ) {
                Icon(Icons.Rounded.Flag, null, Modifier.size(18.dp))
                Text("Report", Modifier.padding(start = 6.dp), style = style)
            }
        } else if (!mine && message.reportedByMe) {
            Text("Reported", style = style)
        }
    }
}

/** A picture for images, a row with its name for everything else. */
@Composable
private fun Attachment(attachment: MessageAttachment, opening: Boolean, thumbnails: Thumbnails, onOpen: () -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    Surface(
        Modifier.clearAndSetSemantics {
            contentDescription = attachment.spoken
            role = Role.Button
            if (opening) stateDescription = "Opening"
            onClick { onOpen(); true }
        },
        shape = shape,
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Box(Modifier.clickable(enabled = !opening, onClick = onOpen), Alignment.Center) {
            if (attachment.isImage) {
                Picture(attachment, thumbnails)
            } else {
                Row(Modifier.heightIn(min = 48.dp).padding(horizontal = 12.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(if (attachment.opensInViewer) Icons.Rounded.PictureAsPdf else Icons.Rounded.Download, null)
                    Column(Modifier.padding(start = 8.dp)) {
                        Text(attachment.filename, maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                        Text(fileSize(attachment.sizeBytes), style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
            if (opening) CircularProgressIndicator()
        }
    }
}

/** Fetched with the person's own sign-in: only the two of them may see it. */
@Composable
private fun Picture(attachment: MessageAttachment, thumbnails: Thumbnails) {
    var image by remember(attachment.id) { mutableStateOf(thumbnails.get(attachment)) }
    var failed by remember(attachment.id) { mutableStateOf(false) }
    LaunchedEffect(attachment.id) {
        if (image == null) {
            image = thumbnails.load(attachment)
            failed = image == null
        }
    }
    Box(Modifier.widthIn(max = 200.dp).fillMaxWidth().height(140.dp), Alignment.Center) {
        val shown = image
        if (shown != null) {
            Image(shown, null, Modifier.fillMaxWidth().height(140.dp), contentScale = ContentScale.Crop)
        } else {
            Text(
                if (failed) "Couldn't load ${attachment.filename}" else "Loading…",
                Modifier.padding(8.dp), style = MaterialTheme.typography.bodySmall, maxLines = 4, overflow = TextOverflow.Ellipsis,
            )
        }
    }
}
