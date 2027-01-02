package pando.screens.sessions

import android.text.format.DateUtils
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import pando.components.ConnectionLost
import pando.data.Session
import pando.theme.pandoColors

/** What a machine has, as Sessions of the TUI lists it: its projects over their worktrees and sessions, and what calls the user. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SessionsScreen(viewModel: SessionsViewModel, place: LazyListState, snackbar: SnackbarHostState) {
	val actions = viewModel.actions
	val machine = viewModel.machine
	val lost = viewModel.lost

	SideEffect {
		if (!place.canScrollBackward) {
			place.requestScrollToItem(0) // or it keeps to its first row, and a project put over that is out of sight
		}
	}

	val now by produceState(System.currentTimeMillis()) {
		while (true) {
			delay(DateUtils.MINUTE_IN_MILLIS)
			value = System.currentTimeMillis()
		}
	}

	Scaffold(
		topBar = {
			Column {
				TopAppBar(
					title = { Text("Sessions") },
					actions = {
						TextButton(onClick = viewModel::pickMachine) {
							Text(viewModel.host.ifEmpty { "Machine" })
						}
					},
				)

				if (lost != null) {
					ConnectionLost(viewModel.host, lost)
				} else if (machine == null && viewModel.host.isNotEmpty()) {
					LinearProgressIndicator(Modifier.fillMaxWidth())
				}
			}
		},
		floatingActionButton = { WaitingButton(viewModel.waiting, viewModel::open) },
		snackbarHost = { SnackbarHost(snackbar) },
	) { room ->
		val setup = machine?.setup ?: return@Scaffold

		LazyColumn(state = place, contentPadding = room) {
			items(viewModel.rows, key = { it.item.key }, contentType = { it.item::class }) { node ->
				when (val item = node.item) {
					is TreeItem.Project -> ProjectRow(
						project = item,
						node = node,
						setup = setup,
						onFold = { viewModel.fold(item) },
						onAdd = { actions.start(item.path) },
						onActions = { viewModel.ask(item) },
					)

					is TreeItem.Worktree -> WorktreeRow(item.workspace, node, setup, onAdd = { actions.start(item.workspace) }) {
						viewModel.ask(item.workspace)
					}

					is TreeItem.Leaf -> SessionRow(item.session, node, setup, now, viewModel::open) { viewModel.ask(item.session) }

					is TreeItem.Started -> TreeRow(node, pandoColors().line) { Faint(item.text, Modifier.padding(start = 4.dp)) }

					is TreeItem.More -> TreeRow(node, pandoColors().line, onClick = { viewModel.toggle(item.key) }) {
						Spacer(Modifier.width(LEVEL))
						Faint("${item.count} more ${item.things}${if (item.count == 1) "" else "s"}")
					}
				}
			}

			item { Spacer(Modifier.size(88.dp)) } // what floats at the bottom covers no row
		}
	}
}

/** The first of the sessions [waiting] for the user, and how many more there are. */
@Composable
private fun WaitingButton(waiting: List<Session>, onOpen: (String) -> Unit) {
	val first = waiting.firstOrNull() ?: return
	val more = if (waiting.size > 1) " +${waiting.size - 1}" else ""

	ExtendedFloatingActionButton(
		onClick = { onOpen(first.id) },
		containerColor = pandoColors().of(first),
		contentColor = MaterialTheme.colorScheme.surface,
	) {
		Text("${first.state.mark} ${first.name}$more", maxLines = 1, overflow = TextOverflow.Ellipsis)
	}
}
