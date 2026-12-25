package com.productexit.app.feature.listing

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.productexit.app.feature.common.Action
import com.productexit.app.feature.common.Badge
import com.productexit.app.feature.common.Banner
import com.productexit.app.feature.common.Browser
import com.productexit.app.feature.common.ButtonKind
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.Loading
import com.productexit.app.feature.common.LocalCore
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.PeButton
import com.productexit.app.feature.common.PeCard
import com.productexit.app.feature.common.SectionTitle
import com.productexit.app.feature.common.SubPage
import com.productexit.app.feature.common.Tone
import com.productexit.app.feature.common.rememberNow
import com.productexit.app.feature.listing.ListingContent.NdaAction
import com.productexit.app.feature.listing.ListingContent.Offer
import com.productexit.app.feature.offers.BidRoute
import com.productexit.app.feature.offers.OfferFormRoute
import com.productexit.app.ui.BrowseRoute
import com.productexit.app.ui.LocalNavigator
import com.productexit.app.ui.OfferThreadRoute
import com.productexit.app.ui.ProfileRoute

/** @param share the seller's share token, which every screen opened from here needs too */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ListingScreen(viewModel: ListingViewModel, share: String?) {
    val state by viewModel.page.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    val core = LocalCore.current
    val context = LocalContext.current
    val now = rememberNow()
    val detail = (state as? Loadable.Loaded)?.value
    val page = remember(detail, now) { detail?.let { ListingContent(it, now) } }
    OnReturn { viewModel.refresh() }
    val live = detail?.takesBids == true
    val owner = LocalLifecycleOwner.current
    LaunchedEffect(live) { if (live) owner.repeatOnLifecycle(Lifecycle.State.RESUMED) { viewModel.followAuction() } }

    SubPage(
        page?.title ?: "Listing",
        actions = {
            if (detail != null && page != null) {
                IconButton({ Browser(context).share(core.siteUrl + detail.path) }) { Icon(Icons.Rounded.Share, "Share") }
                if (page.isOthers) MoreMenu { navigator.requireSignIn { navigator.go(ReportRoute(detail.id)) } }
            }
        },
    ) { modifier ->
        when (val shown = state) {
            Loadable.Loading -> Loading(modifier)
            is Loadable.Failed -> PullToRefreshBox(false, { viewModel.refresh(pulled = true) }, modifier) {
                Message(
                    title = if (shown.gone) "Listing not found" else "Couldn't load this listing",
                    text = if (shown.gone) ListingViewModel.missingText(shown.message) else shown.message,
                    primary = if (shown.gone) Action("Back to the marketplace") { navigator.tab(BrowseRoute) }
                    else Action("Try again") { viewModel.refresh(pulled = true) },
                    modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()),
                )
            }
            is Loadable.Loaded -> PullToRefreshBox(shown.refreshing, { viewModel.refresh(pulled = true) }, modifier) {
                if (page != null) Sections(viewModel, shown.value, page, share, shown.refreshError)
            }
        }
    }
}

@Composable
private fun MoreMenu(onReport: () -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        IconButton({ open = true }) { Icon(Icons.Rounded.MoreVert, "More") }
        DropdownMenu(open, { open = false }) {
            DropdownMenuItem({ Text("Report this listing") }, {
                open = false
                onReport()
            })
        }
    }
}

@Composable
private fun Sections(viewModel: ListingViewModel, detail: ListingDetail, page: ListingContent, share: String?, refreshError: String?) {
    val navigator = LocalNavigator.current
    val core = LocalCore.current
    val context = LocalContext.current
    val now = rememberNow()
    val asked by viewModel.watching.collectAsStateWithLifecycle()
    val notice by viewModel.notice.collectAsStateWithLifecycle()
    val room by viewModel.room.collectAsStateWithLifecycle()
    val export by viewModel.export.collectAsStateWithLifecycle()
    var leaving by remember { mutableStateOf<ListingContent.Destination?>(null) }
    var noApp by remember { mutableStateOf(false) }
    ShowFile(export.ready, { core.files.share(context, it.file, it.contentType) }) { worked ->
        viewModel.exportShown()
        noApp = !worked
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(pagePadding),
        verticalArrangement = Arrangement.spacedBy(20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (refreshError != null) section("error") { ErrorText("Couldn't refresh. $refreshError") }
        section("header") {
            Column {
                HeaderSection(page, detail, asked ?: (detail.viewer?.watching == true)) { on ->
                    navigator.requireSignIn { viewModel.setWatching(on) }
                }
                ErrorText(notice)
            }
        }
        page.earlyAccess?.let { section("early") { Banner(it, tone = Tone.Amber) } }
        section("price") { PriceSection(page.price, now) }
        section("actions") { Actions(detail, page, share) }
        section("room") { RoomSection(room, detail, page.title, onRetry = { viewModel.refresh(pulled = true) }) }
        if (page.video != null || page.images.isNotEmpty()) section("gallery") { GallerySection(page) }
        section("metrics") { MetricsSection(page.metrics) }
        page.channel?.let { section("channel") { ChannelSection(it) { to -> leaving = to } } }
        if (page.saas.isNotEmpty()) section("saas") { SaasSection(page.saas) }
        page.traffic?.let { section("traffic") { TrafficSection(it) } }
        section("disclaimer") {
            Text(page.disclaimer, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        page.bids?.let { section("bids") { BidsSection(it) } }
        page.mrr?.let {
            section("mrr") { MrrCard(it, if (noApp) export.copy(problem = DataRoomViewModel.NO_APP) else export, viewModel::exportFigures) }
        }
        page.about?.let { section("about") { AboutSection(it) } }
        if (page.socials.isNotEmpty() || page.links.isNotEmpty()) section("links") { LinksSection(page) { leaving = it } }
        if (page.inclusions.isNotEmpty()) section("inclusions") { InclusionsSection(page.inclusions) }
        page.tech?.let { section("tech") { TechSection(it) } }
        page.code?.let { section("code") { CodeSection(it) } }
        section("terms") { TermsSection(page.terms) }
        section("checks") { ChecksSection(page) }
        section("seller") { SellerSection(page.seller) { navigator.go(ProfileRoute(page.seller.id)) } }
    }
    LeavingDialog(leaving) { leaving = null }
}

private fun LazyListScope.section(key: String, content: @Composable () -> Unit) =
    item(key) { Box(Modifier.widthIn(max = 640.dp).fillMaxWidth()) { content() } }

/** What this visitor can do, from the server's state. */
@Composable
private fun Actions(detail: ListingDetail, page: ListingContent, share: String?) = Gap {
    val navigator = LocalNavigator.current
    val area = page.actions
    area.nda?.let { NdaCard(it, detail, share) }
    val takesOffers = area.offer is Offer.Open || area.offer is Offer.Bidding
    if (area.requirements.isNotEmpty() && (takesOffers || area.nda?.action == NdaAction.Sign)) {
        Banner(area.requirements.joinToString("\n") { "• $it" }, title = "This seller requires buyers to have")
    }
    when (val offer = area.offer) {
        is Offer.YourDeal -> WebsiteCard("You have a deal in progress on this listing.", "Open your deal room", { navigator.openPath("/deals/${offer.dealId}") }, true)
        Offer.YourListing -> WebsiteCard("This is your listing. Review offers and edit it in Studio.", "Open Studio", { navigator.openPath("/studio") })
        is Offer.Closed -> Banner(offer.text)
        is Offer.Bidding -> {
            Banner(offer.standing ?: offer.minimum, tone = Tone.Brand, title = if (offer.standing != null) offer.minimum else null)
            PeButton("Place a bid", { navigator.requireSignIn { navigator.go(BidRoute(detail.id, share)) } })
        }
        is Offer.Pending -> {
            Banner(offer.text, tone = if (offer.theirMove) Tone.Amber else Tone.Brand)
            PeButton(
                if (offer.theirMove) "Answer the seller" else "See your offer", { navigator.go(OfferThreadRoute(offer.offerId)) },
                kind = if (offer.theirMove) ButtonKind.Primary else ButtonKind.Outline,
            )
        }
        Offer.Open -> {
            PeButton("Make an offer", { navigator.requireSignIn { navigator.go(OfferFormRoute(detail.id, share)) } })
            PeButton(
                "Buy at asking price", { navigator.requireSignIn { navigator.go(OfferFormRoute(detail.id, share, atAskingPrice = true)) } },
                kind = ButtonKind.Outline,
            )
        }
    }
    if (page.isOthers) {
        PeButton(
            "Message the seller",
            { navigator.requireSignIn { navigator.go(AskSellerRoute(detail.id, page.title, detail.seller.displayName)) } },
            kind = ButtonKind.Outline,
        )
    }
}

@Composable
private fun NdaCard(nda: ListingContent.NdaNotice, detail: ListingDetail, share: String?) = PeCard {
    val navigator = LocalNavigator.current
    Gap {
        SectionTitle(nda.title)
        Text(nda.message)
        if (nda.hidden.isNotEmpty() && (!nda.unlocked || nda.action == NdaAction.ReviewSigned)) {
            FlowRow(
                Modifier.clearAndSetSemantics { contentDescription = "Hidden until the NDA is approved: ${nda.hidden.joinToString(", ")}" },
                Arrangement.spacedBy(6.dp), Arrangement.spacedBy(6.dp),
            ) { nda.hidden.forEach { Badge(it) } }
        }
        nda.standing?.let { Banner(it, tone = Tone.Brand) }
        when (val action = nda.action) {
            null -> Unit
            NdaAction.Sign, NdaAction.SignIn ->
                PeButton(action.title, { navigator.requireSignIn { navigator.go(NdaRoute(detail.id, share)) } })
            NdaAction.ReviewSigned -> PeButton(action.title, { navigator.openPath("/studio/ndas") }, kind = ButtonKind.Outline)
        }
        if (nda.hasSignedCopy) LinkButton("Your signed copy", { navigator.go(SignedCopiesRoute(detail.id)) })
    }
}

/** Shown only when the seller shares something with them. */
@Composable
private fun RoomSection(room: Loadable<DataRoom?>, detail: ListingDetail, name: String, onRetry: () -> Unit) {
    val navigator = LocalNavigator.current
    when (room) {
        Loadable.Loading -> Unit
        is Loadable.Failed -> if (!room.gone) {
            PeCard {
                Gap {
                    SectionTitle("Data room")
                    Text("Couldn't load the data room. ${room.message}")
                    PeButton("Try again", onRetry, kind = ButtonKind.Outline)
                }
            }
        }
        is Loadable.Loaded -> room.value?.let { shared ->
            PeCard {
                Gap {
                    SectionTitle("Data room")
                    Text("Files the seller has shared for this sale.")
                    val fresh = shared.folders.sumOf { folder -> folder.files.count { it.new } }
                    if (fresh > 0) Badge(if (fresh == 1) "1 new file" else "$fresh new files", Tone.Brand)
                    PeButton("Open the data room", { navigator.go(DataRoomRoute(detail.id, name)) }, kind = ButtonKind.Outline)
                }
            }
        }
    }
}
