package com.productexit.app.feature.browse

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.PreviewLightDark
import androidx.compose.ui.unit.dp
import com.productexit.app.core.formatApproxMoney
import com.productexit.app.core.formatMoney
import com.productexit.app.model.Auction
import com.productexit.app.model.Category
import com.productexit.app.model.ListingSummary
import com.productexit.app.model.ListingType
import com.productexit.app.model.Stage
import com.productexit.app.model.Traction
import com.productexit.app.ui.theme.ProductExitTheme
import java.text.NumberFormat
import java.time.Duration
import java.time.Instant

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ListingCard(listing: ListingSummary, now: Instant, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val colors = MaterialTheme.colorScheme
    Card(
        onClick = onClick,
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(containerColor = colors.surface, contentColor = colors.onSurface),
        border = BorderStroke(1.dp, colors.outlineVariant),
    ) {
        Column(Modifier.padding(20.dp)) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Badge(listing.category.label, colors.surfaceVariant, colors.onSurfaceVariant)
                if (listing.stage != Stage.Unknown) Badge(listing.stage.label, colors.primaryContainer, colors.onPrimaryContainer)
                if (listing.auction != null) Badge("Auction", colors.inverseSurface, colors.inverseOnSurface)
                if (listing.featured) Badge("Featured", colors.primaryContainer, colors.onPrimaryContainer)
                if (listing.earlyAccess) Badge("Early access", colors.tertiaryContainer, colors.onTertiaryContainer)
                if (listing.ndaRequired) Badge("NDA", colors.tertiaryContainer, colors.onTertiaryContainer)
                if (listing.domainUnverified) Badge("Unverified domain", colors.tertiaryContainer, colors.onTertiaryContainer)
                if (listing.revenueVerified) Badge("Verified revenue", colors.primaryContainer, colors.onPrimaryContainer)
            }
            Text(listing.name, Modifier.padding(top = 12.dp), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            Text(
                listing.tagline,
                Modifier.padding(top = 4.dp),
                style = MaterialTheme.typography.bodyMedium,
                color = colors.onSurfaceVariant,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
            Surface(Modifier.fillMaxWidth().padding(top = 16.dp), RoundedCornerShape(12.dp), colors.surfaceVariant) {
                FlowRow(
                    Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
                    horizontalArrangement = Arrangement.spacedBy(24.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    metrics(listing).forEach { (label, value) ->
                        // Read together, as "MRR $1,200".
                        Column(Modifier.semantics(mergeDescendants = true) {}) {
                            Text(label, style = MaterialTheme.typography.labelMedium, color = colors.onSurfaceVariant)
                            Text(value, style = MaterialTheme.typography.titleSmall, color = colors.onSurface)
                        }
                    }
                }
            }
            HorizontalDivider(Modifier.padding(top = 16.dp), color = colors.outlineVariant)
            Price(listing, now)
        }
    }
}

@Composable
private fun Price(listing: ListingSummary, now: Instant) {
    val colors = MaterialTheme.colorScheme
    val auction = listing.auction
    val (label, cents) = when {
        auction == null -> "Asking price" to listing.askingPriceCents
        auction.currentBidCents == null -> "Starting bid" to auction.startingBidCents
        else -> "Current bid" to auction.currentBidCents
    }
    Column(Modifier.padding(top = 12.dp)) {
        Text(label, style = MaterialTheme.typography.labelMedium, color = colors.onSurfaceVariant)
        Text(formatMoney(cents, listing.currency), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.ExtraBold)
        val converted = listing.displayPriceCents
        val convertedTo = listing.displayCurrency
        if (converted != null && !convertedTo.isNullOrEmpty() && convertedTo != listing.currency) {
            Text(formatApproxMoney(converted, convertedTo), style = MaterialTheme.typography.bodySmall, color = colors.onSurfaceVariant)
        }
        if (auction != null) {
            Row(Modifier.padding(top = 4.dp)) {
                Text(auctionLine(auction, now), style = MaterialTheme.typography.bodySmall, color = colors.onSurfaceVariant)
            }
        }
    }
}

@Composable
private fun Badge(text: String, background: Color, foreground: Color) {
    Surface(shape = RoundedCornerShape(6.dp), color = background, contentColor = foreground) {
        Text(text, Modifier.padding(horizontal = 8.dp, vertical = 3.dp), style = MaterialTheme.typography.labelMedium)
    }
}

/** Post-revenue cards show revenue, pre-revenue ones traction. A masked or missing figure is a dash, never 0. */
internal fun metrics(listing: ListingSummary): List<Pair<String, String>> {
    val count = NumberFormat.getIntegerInstance()
    val age = "Age" to if (listing.ageMonths < 1) "<1 mo" else "${listing.ageMonths} mo"
    return when (listing.stage) {
        Stage.PostRevenue -> listOf(
            "MRR" to (listing.mrrCents?.let { formatMoney(it, listing.currency) } ?: "—"),
            "Customers" to (listing.payingCustomers?.let(count::format) ?: "—"),
            age,
        )
        Stage.PreRevenue -> listing.traction.take(2).map { it.label to count.format(it.value) } + age
        Stage.Unknown -> listOf(age)
    }
}

internal fun auctionLine(auction: Auction, now: Instant): String = listOfNotNull(
    if (auction.bidCount == 1) "1 bid" else "${auction.bidCount} bids",
    auction.endsAt?.let { timeLeft(it, now) },
    if (auction.reserveMet) "Reserve met" else null,
).joinToString(" · ")

private fun timeLeft(end: Instant, now: Instant): String {
    val left = Duration.between(now, end)
    val minutes = left.toMinutes()
    return when {
        left.isNegative || left.isZero -> "Ended"
        minutes < 1 -> "Under a minute left"
        minutes < 60 -> "${minutes}m left"
        minutes < 24 * 60 -> "${minutes / 60}h ${minutes % 60}m left"
        else -> "${minutes / (24 * 60)}d ${minutes / 60 % 24}h left"
    }
}

@PreviewLightDark
@Composable
private fun ListingCardPreview() = ProductExitTheme {
    ListingCard(
        ListingSummary(
            id = "1", name = "Invoicely", tagline = "Invoices that chase themselves", category = Category.Finance,
            stage = Stage.PreRevenue, listingType = ListingType.FixedPrice, askingPriceCents = 6_400_000, currency = "USD",
            publishedAt = Instant.EPOCH, ageMonths = 14, traction = listOf(Traction("Waitlist", 1200)), ndaRequired = true,
        ),
        now = Instant.EPOCH,
        onClick = {},
    )
}
