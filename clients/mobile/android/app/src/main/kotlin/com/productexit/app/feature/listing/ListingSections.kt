package com.productexit.app.feature.listing

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.VerifiedUser
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.productexit.app.feature.common.Avatar
import com.productexit.app.feature.common.Badge
import com.productexit.app.feature.common.Browser
import com.productexit.app.feature.common.ConfirmDialog
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.ProductLogo
import com.productexit.app.feature.common.RemoteImage
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.common.WatchHeart
import java.time.Instant

// The parts of a listing's page that only show something. Each has its words from ListingContent.

private val muted: Color @Composable get() = MaterialTheme.colorScheme.onSurfaceVariant

@Composable
private fun Small(text: String, modifier: Modifier = Modifier) = Text(text, modifier, style = MaterialTheme.typography.bodySmall, color = muted)

@Composable
fun SourceLine(source: ListingContent.Source) = Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
    val color = if (source.isCurrent) MaterialTheme.colorScheme.primary else muted
    Icon(if (source.isCurrent) Icons.Rounded.VerifiedUser else Icons.Rounded.History, null, Modifier.size(18.dp), color)
    Text(source.text, style = MaterialTheme.typography.labelLarge, color = color)
}

/** A row of wrapped pieces. */
@Composable
private fun Wrap(modifier: Modifier = Modifier, gap: Int = 8, content: @Composable () -> Unit) =
    FlowRow(modifier, Arrangement.spacedBy(gap.dp), Arrangement.spacedBy(8.dp)) { content() }

/** Label and value, read together. */
@Composable
private fun Fact(figure: ListingContent.Figure) = Column(Modifier.semantics(mergeDescendants = true) {}) {
    Small(figure.label)
    Text(figure.value, style = MaterialTheme.typography.titleMedium)
    if (figure.selfReported) Text("Self-reported", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.tertiary)
}

/** On each side of the line, or one under the other when they don't fit. */
@Composable
private fun Sides(modifier: Modifier = Modifier, start: @Composable () -> Unit, end: @Composable () -> Unit) =
    FlowRow(modifier.fillMaxWidth(), Arrangement.SpaceBetween, Arrangement.spacedBy(4.dp), itemVerticalAlignment = Alignment.CenterVertically) {
        start()
        end()
    }

@Composable
fun HeaderSection(page: ListingContent, detail: ListingDetail, watching: Boolean, onWatch: (Boolean) -> Unit) = Gap {
    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) {
        ProductLogo(page.title, LocalCore.current.imageUrl(detail.logoUrl), 64.dp)
        if (page.isOthers) WatchHeart(page.title, watching, onWatch)
    }
    Text(page.title, Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.ExtraBold)
    Small(listOfNotNull(page.type, page.category).joinToString(" · "))
    Wrap { page.badges.forEach { (text, tone) -> Badge(text, tone) } }
    if (detail.tagline.isNotEmpty()) Text(detail.tagline, style = MaterialTheme.typography.bodyLarge, color = muted)
    Small(page.subtitle)
}

@Composable
fun PriceSection(price: ListingContent.Price, now: Instant) = PeCard {
    Column(Modifier.semantics(mergeDescendants = true) {}, Arrangement.spacedBy(4.dp)) {
        Small(price.label)
        Text(price.amount, style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.ExtraBold)
        price.approximate?.let { Small(it, Modifier.semantics { contentDescription = it.replace("≈", "About") }) }
        price.multiple?.let { Small(it, Modifier.semantics { contentDescription = it.replace("≈", "About").replace("×", " times") }) }
        price.auctionStatus(now)?.let { text ->
            val spoken = price.auctionStatus(now, spoken = true).orEmpty()
            Small(text, Modifier.semantics { contentDescription = spoken })
        }
        price.ends(now)?.let { Small(it) }
    }
}

@Composable
fun GallerySection(page: ListingContent) {
    val core = LocalCore.current
    val context = LocalContext.current
    val urls = page.images.mapNotNull { core.imageUrl(it.url) }
    var open by rememberSaveable { mutableStateOf<Int?>(null) }
    Gap {
        page.video?.let { video ->
            Surface(
                { Browser(context).openTab(video.url) }, Modifier.fillMaxWidth().semantics { role = Role.Button },
                shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.inverseSurface,
            ) {
                Row(Modifier.padding(20.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                    Icon(Icons.Rounded.PlayArrow, null, Modifier.size(32.dp))
                    Text(video.title, style = MaterialTheme.typography.titleMedium)
                }
            }
        }
        if (urls.isNotEmpty()) {
            val pager = rememberPagerState { urls.size }
            HorizontalPager(pager, pageSpacing = 8.dp) { index ->
                val label = "Photo ${index + 1} of ${urls.size}"
                RemoteImage(
                    urls[index], label,
                    Modifier.fillMaxWidth().aspectRatio(1.6f).clip(RoundedCornerShape(12.dp))
                        .background(MaterialTheme.colorScheme.surfaceContainer).clickable(onClickLabel = "Open full screen") { open = index },
                    ContentScale.Fit,
                ) {
                    Box(Modifier.fillMaxWidth().aspectRatio(1.6f).background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(12.dp)))
                }
            }
            if (urls.size > 1) Small("${pager.currentPage + 1} of ${urls.size}", Modifier.align(Alignment.CenterHorizontally).clearAndSetSemantics {})
        }
    }
    open?.let { if (it < urls.size) PhotoViewer(urls, page.title, it) { open = null } }
}

@Composable
fun MetricsSection(grid: ListingContent.MetricsGrid) = PeCard {
    Gap {
        grid.verifiedBy?.let { SourceLine(it) }
        Wrap(gap = 28) { grid.figures.forEach { Fact(it) } }
    }
}

@Composable
fun ChannelSection(channel: ListingContent.Channel, onLeave: (ListingContent.Destination) -> Unit) = PeCard {
    Gap {
        SectionTitle("The channel")
        channel.link?.let { LinkButton(it.label, { onLeave(it) }) }
        Wrap(gap = 28) { channel.facts.forEach { Fact(it) } }
        channel.review?.let {
            Text(it, style = MaterialTheme.typography.titleSmall)
            Small(channel.reviewExplained)
        }
        channel.contentNotes?.let { Part("Content notes from the seller", it) }
        Part("How the channel transfers", channel.transfer)
    }
}

@Composable
private fun Part(title: String, text: String) = Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
    Text(title, Modifier.semantics { heading() }, style = MaterialTheme.typography.titleSmall)
    Text(text, style = MaterialTheme.typography.bodyMedium)
}

@Composable
fun SaasSection(figures: List<ListingContent.SaasFigure>) = PeCard {
    var explained by rememberSaveable { mutableStateOf<String?>(null) }
    Gap {
        SectionTitle("Metrics")
        Small("Computed the same way on every listing. Tap a name for how.")
        figures.forEach { figure ->
            val isOpen = explained == figure.label
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Column(
                Modifier.fillMaxWidth().heightIn(min = 48.dp)
                    .clickable(onClickLabel = if (isOpen) "Hide how it's worked out" else "Show how it's worked out") {
                        explained = figure.label.takeIf { !isOpen }
                    },
                Arrangement.spacedBy(6.dp, Alignment.CenterVertically),
            ) {
                Sides(
                    start = { Text(figure.label, style = MaterialTheme.typography.bodyLarge) },
                    end = {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text(figure.value, style = MaterialTheme.typography.titleMedium)
                            Badge(
                                figure.source,
                                when (figure.source) {
                                    "Verified" -> Tone.Brand
                                    "Partial" -> Tone.Amber
                                    else -> Tone.Neutral
                                },
                            )
                        }
                    },
                )
                if (isOpen) Small("${figure.definition} ${figure.sourceHelp}")
            }
        }
    }
}

@Composable
fun TrafficSection(traffic: ListingContent.Traffic) = PeCard {
    Gap {
        SectionTitle("Traffic")
        SourceLine(traffic.verifiedBy)
        Wrap(gap = 28) { traffic.facts.forEach { Fact(it) } }
        traffic.months.forEach { month ->
            Column(
                Modifier.fillMaxWidth().clearAndSetSemantics {
                    contentDescription = "${month.label}: ${month.visitors} visitors, ${month.pageviews} pageviews"
                },
                Arrangement.spacedBy(4.dp),
            ) {
                Sides(start = { Small(month.label) }, end = { Text(month.visitors, style = MaterialTheme.typography.bodyMedium) })
                Box(
                    Modifier.fillMaxWidth(month.share.coerceIn(0.01f, 1f)).height(8.dp)
                        .background(MaterialTheme.colorScheme.primary, RoundedCornerShape(4.dp)),
                )
            }
        }
    }
}

@Composable
fun BidsSection(history: ListingContent.BidHistory) = PeCard {
    Gap {
        SectionTitle("Bid history")
        if (history.rows.isEmpty()) Text(history.empty, color = muted)
        history.rows.forEachIndexed { index, row ->
            if (index > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Sides(
                Modifier.semantics(mergeDescendants = true) {},
                start = {
                    Column {
                        Text(row.bidder, fontWeight = if (row.bidder == "You") FontWeight.Bold else null)
                        Small(row.whenPlaced)
                    }
                },
                end = { Text(row.amount, style = MaterialTheme.typography.titleMedium) },
            )
        }
    }
}

@Composable
fun AboutSection(about: ListingContent.About) = PeCard {
    var all by rememberSaveable { mutableStateOf(false) }
    Gap {
        if (about.description.isNotEmpty()) {
            SectionTitle(about.title)
            Text(if (all) about.description else about.preview ?: about.description)
            about.readAll?.let { label ->
                LinkButton(
                    if (all) "Show less" else label, { all = !all },
                    Modifier.semantics { stateDescription = if (all) "Expanded" else "Collapsed" },
                )
            }
        }
        if (about.saleReason.isNotEmpty()) Part("Why the seller is selling", about.saleReason)
    }
}

@Composable
fun LinksSection(page: ListingContent, onLeave: (ListingContent.Destination) -> Unit) = PeCard {
    Gap {
        SectionTitle("Links")
        Wrap {
            (page.socials + page.links).forEach { link ->
                LinkButton(link.label, { onLeave(link) }, Modifier.semantics { contentDescription = "${link.label}, on ${link.host}" })
            }
        }
    }
}

/** Asked before a link of the seller's opens. */
@Composable
fun LeavingDialog(to: ListingContent.Destination?, onStay: () -> Unit) {
    if (to == null) return
    val context = LocalContext.current
    ConfirmDialog(
        "You're leaving Product Exit",
        "This link is added by the seller and goes to a site we don't control. Only continue if you trust it.\n\n${to.url}",
        "Open ${to.host}",
        onConfirm = {
            onStay()
            Browser(context).openOutside(to.url)
        },
        onDismiss = onStay, dismiss = "Stay here",
    )
}

@Composable
fun InclusionsSection(items: List<String>) = PeCard {
    Gap {
        SectionTitle("What's included in the sale")
        items.forEach { Ticked(it) }
    }
}

@Composable
private fun Ticked(title: String, detail: String = "") = Row(
    Modifier.semantics(mergeDescendants = true) {}, horizontalArrangement = Arrangement.spacedBy(10.dp),
) {
    Icon(Icons.Rounded.CheckCircle, null, Modifier.size(22.dp), MaterialTheme.colorScheme.primary)
    Column {
        Text(title)
        if (detail.isNotEmpty()) Small(detail)
    }
}

@Composable
fun TechSection(tech: ListingContent.Tech) = PeCard {
    Gap {
        SectionTitle("Tech & infrastructure")
        if (tech.stack.isNotEmpty()) Wrap { tech.stack.forEach { Badge(it) } }
        if (tech.languages.isNotEmpty()) {
            Text(
                tech.languages.joinToString(" · ") { "${it.name} ${it.share}" },
                Modifier.semantics { contentDescription = "Languages: " + tech.languages.joinToString(", ") { "${it.name} ${it.share}" } },
                style = MaterialTheme.typography.bodyMedium,
            )
        }
        tech.summary?.let { Small(it) }
        tech.services.forEach { service ->
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Sides(
                Modifier.semantics(mergeDescendants = true) {},
                start = {
                    Column {
                        Small(service.layer)
                        Text(service.service)
                        if (service.transfersAs.isNotEmpty()) Small("Transfers as: ${service.transfersAs}")
                    }
                },
                end = {
                    val spoken = "Monthly cost ${if (service.cost == "—") "not given" else service.cost}"
                    Text(service.cost, Modifier.semantics { contentDescription = spoken }, style = MaterialTheme.typography.titleSmall)
                },
            )
        }
    }
}

@Composable
fun CodeSection(code: ListingContent.Code) = PeCard {
    Gap {
        SectionTitle("Code")
        if (code.verified) Badge("Verified via GitHub", Tone.Brand)
        Wrap(gap = 28) { code.facts.forEach { Fact(it) } }
        code.languages?.let { Text(it, style = MaterialTheme.typography.bodyMedium) }
        code.repositories?.let { Small("Repositories: $it") }
        Small(code.note)
    }
}

@Composable
fun TermsSection(terms: ListingContent.Terms) = PeCard {
    Gap {
        SectionTitle("Escrow and handover")
        Text(terms.escrow)
        terms.handover?.let { Small(it) }
    }
}

@Composable
fun ChecksSection(page: ListingContent) = PeCard {
    Gap {
        SectionTitle("Verification")
        if (page.checks.isEmpty()) Text(page.noChecks, color = muted)
        page.checks.forEach { Ticked(it.title, it.detail) }
    }
}

@Composable
fun SellerSection(seller: ListingContent.SellerCard, onOpen: () -> Unit) = PeCard(onClick = onOpen.takeIf { seller.opensProfile }) {
    Gap {
        Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            Avatar(seller.name, LocalCore.current.imageUrl(seller.avatarUrl), 48.dp)
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(seller.name, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                Small(seller.subtitle)
                Small(seller.rating)
                Wrap {
                    if (seller.identityVerified) Badge("Identity verified", Tone.Brand)
                    if (seller.backgroundClear) Badge("Background check clear", Tone.Good)
                }
            }
        }
        Wrap(gap = 28) { seller.facts.forEach { Fact(it) } }
    }
}

/** Why an action isn't offered, or that it was done on the website. */
@Composable
fun WebsiteCard(text: String, label: String, onClick: () -> Unit, primary: Boolean = false) = PeCard {
    Gap {
        Text(text)
        PeButton(label, onClick, kind = if (primary) ButtonKind.Primary else ButtonKind.Outline)
    }
}
