package com.productexit.app.feature.common

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.productexit.app.model.ListingSummary
import com.productexit.app.model.Stage
import java.time.Instant
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay

/** The time, moving on twice a minute, for auctions. */
@Composable
fun rememberNow(): Instant {
    val now by produceState(Instant.now()) {
        while (true) {
            delay(30.seconds)
            value = Instant.now()
        }
    }
    return now
}

/**
 * Follows the web's `listing-card.tsx`. TalkBack reads it as one item.
 *
 * @param watching null for no heart. The heart sits beside the card's own click, never inside it.
 */
@Composable
fun ListingCard(
    listing: ListingSummary,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    now: Instant = rememberNow(),
    watching: Boolean? = null,
    onWatch: (Boolean) -> Unit = {},
) {
    val facts = remember(listing) { ListingFacts(listing) }
    val colors = MaterialTheme.colorScheme
    val type = MaterialTheme.typography
    val core = LocalCore.current
    Box(modifier) {
        PeCard(onClick = onClick) {
            Text(facts.kind, Modifier.padding(end = 40.dp), style = type.labelMedium, color = colors.onSurfaceVariant)
            FlowRow(
                Modifier.padding(top = 8.dp, end = 40.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                if (listing.stage != Stage.Unknown) {
                    Badge(listing.stage.label, if (listing.stage == Stage.PostRevenue) Tone.Brand else Tone.Amber)
                }
                // The listing's own page has every badge.
                facts.badges.filter { it != ListingFacts.Badge.CodeScanned }.forEach { Badge(it.label, it.tone) }
            }
            Row(
                Modifier.padding(top = 14.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ProductLogo(listing.name, core.imageUrl(listing.logoUrl))
                Text(listing.name, style = type.titleLarge, fontWeight = FontWeight.Bold)
            }
            Text(
                listing.tagline,
                Modifier.padding(top = 8.dp),
                style = type.bodyMedium,
                color = colors.onSurfaceVariant,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
            MetricTray(facts.metrics, Modifier.padding(top = 16.dp))
            if (facts.techStack.isNotEmpty()) {
                FlowRow(
                    Modifier.padding(top = 12.dp),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) { facts.techStack.take(3).forEach { Badge(it) } }
            }
            HorizontalDivider(Modifier.padding(vertical = 16.dp), color = colors.outlineVariant)
            ListingPrice(listing, now)
        }
        if (watching != null) WatchHeart(listing.name, watching, onWatch, Modifier.align(Alignment.TopEnd).padding(6.dp))
    }
}

@Composable
fun WatchHeart(name: String, watching: Boolean, onChange: (Boolean) -> Unit, modifier: Modifier = Modifier) {
    IconToggleButton(watching, onChange, modifier) {
        Icon(
            if (watching) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
            contentDescription = "Watch $name",
            tint = if (watching) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** A few figures in a tray. They wrap when the text is large. */
@Composable
fun MetricTray(metrics: List<ListingFacts.Metric>, modifier: Modifier = Modifier) {
    val colors = MaterialTheme.colorScheme
    Surface(modifier.fillMaxWidth(), RoundedCornerShape(12.dp), colors.surfaceContainerLow) {
        FlowRow(
            Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
            horizontalArrangement = Arrangement.spacedBy(24.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            metrics.forEach { metric ->
                // Read together, as "MRR $1,200".
                Column(Modifier.semantics(mergeDescendants = true) {}) {
                    Text(metric.label, style = MaterialTheme.typography.labelMedium, color = colors.onSurfaceVariant)
                    Text(
                        metric.value ?: "—",
                        if (metric.value == null) Modifier.semantics { contentDescription = "Not shown" } else Modifier,
                        style = MaterialTheme.typography.titleSmall,
                    )
                }
            }
        }
    }
}

@Composable
fun ListingPrice(listing: ListingSummary, now: Instant = rememberNow(), modifier: Modifier = Modifier) {
    val price = remember(listing) { ListingFacts(listing).price }
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val type = MaterialTheme.typography
    Column(modifier) {
        Text(price.label, style = type.labelMedium, color = muted)
        Text(price.amount, style = type.headlineSmall, fontWeight = FontWeight.ExtraBold)
        price.approximate?.let {
            Text(it, Modifier.semantics { contentDescription = it.replace("≈", "About") }, style = type.bodySmall, color = muted)
        }
        listing.auction?.let {
            val spoken = auctionStatus(it, now, spoken = true)
            Text(
                auctionStatus(it, now),
                Modifier.padding(top = 4.dp).semantics { contentDescription = spoken },
                style = type.bodySmall,
                color = muted,
            )
        }
    }
}
