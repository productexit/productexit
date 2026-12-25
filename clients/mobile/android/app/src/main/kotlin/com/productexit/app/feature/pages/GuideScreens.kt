package com.productexit.app.feature.pages

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.productexit.app.feature.common.ErrorText
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.LoadableContent
import com.productexit.app.feature.common.MarkdownText
import com.productexit.app.feature.common.Message
import com.productexit.app.feature.common.SubPage
import com.productexit.app.ui.GuideRoute
import com.productexit.app.ui.LocalNavigator

/** Every guide, newest first. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun GuidesScreen(vm: PageViewModel<List<Guide>>) {
    val state by vm.state.collectAsStateWithLifecycle()
    val navigator = LocalNavigator.current
    SubPage("Guides") { modifier ->
        LoadableContent(state, vm::refresh, modifier) { guides ->
            val loaded = state as? Loadable.Loaded
            PullToRefreshBox(loaded?.refreshing == true, vm::refresh, modifier) {
                LazyColumn(Modifier.fillMaxSize()) {
                    loaded?.refreshError?.let { item { ErrorText("This may be out of date. $it", Modifier.padding(horizontal = 20.dp)) } }
                    if (guides.isEmpty()) {
                        item {
                            Message(
                                "No guides yet", "Guides appear here when they are published. Pull down to check again.",
                                Modifier.fillParentMaxSize(),
                            )
                        }
                    } else {
                        item {
                            Quiet(
                                "Valuation, due diligence, deal structure, escrow and handover, written for first-time sellers and buyers.",
                                Modifier.padding(20.dp),
                            )
                        }
                        items(guides, { it.slug }) { guide ->
                            GuideRow(guide) { navigator.go(GuideRoute(guide.slug)) }
                            HorizontalDivider()
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun GuideRow(guide: Guide, onClick: () -> Unit) {
    Column(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(role = Role.Button, onClick = onClick).semantics(mergeDescendants = true) {}
            .padding(horizontal = 20.dp, vertical = 14.dp),
        Arrangement.spacedBy(4.dp),
    ) {
        val line = guide.listLine()
        if (line.isNotEmpty()) Quiet(line)
        Text(guide.title, style = MaterialTheme.typography.titleMedium)
        Quiet(guide.description)
    }
}

/** One guide. Links to pages the app has open here, the rest in the browser. */
@Composable
fun GuideScreen(vm: PageViewModel<Guide>) {
    val state by vm.state.collectAsStateWithLifecycle()
    SubPage((state as? Loadable.Loaded)?.value?.title ?: "Guide") { modifier ->
        RefreshablePage(state, vm::refresh, modifier) { guide ->
            PageTitle(guide.title)
            Quiet(guide.byline())
            Quiet(guide.description, large = true)
            HorizontalDivider()
            MarkdownText(guide.body)
        }
    }
}
