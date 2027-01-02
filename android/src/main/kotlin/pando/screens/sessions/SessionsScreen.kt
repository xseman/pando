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
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import pando.components.ConnectionLost
import pando.components.Menu
import pando.data.Machine
import pando.data.MachineRepository
import pando.data.SessionState
import pando.theme.pandoColors

/** What a machine has, as Sessions of the TUI lists it: its projects over their worktrees and sessions, and what calls the user. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SessionsScreen(
	repository: MachineRepository,
	actions: Actions,
	place: LazyListState,
	snackbar: SnackbarHostState,
	toggled: Set<String>,
	onToggle: (String) -> Unit,
	onOpen: (String) -> Unit,
	onMachine: () -> Unit,
) {
	val machine = repository.machine
	val lost = repository.lost
	val rows = remember(machine, toggled) { machine?.let { treeOf(it, toggled) }.orEmpty() }

	SideEffect {
		if (!place.canScrollBackward) {
			place.requestScrollToItem(0) // or it keeps to its first item, and a project put over that is out of sight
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
						TextButton(onClick = onMachine) {
							Text(repository.host.ifEmpty { "Machine" })
						}
					},
				)

				if (lost != null) {
					ConnectionLost(repository.host, lost)
				} else if (machine == null && repository.host.isNotEmpty()) {
					LinearProgressIndicator(Modifier.fillMaxWidth())
				}
			}
		},
		floatingActionButton = { machine?.let { WaitingButton(it, onOpen) } },
		snackbarHost = { SnackbarHost(snackbar) },
	) { room ->
		val setup = machine?.setup ?: return@Scaffold

		fun fold(project: TreeItem.Project) {
			onToggle(project.key)

			if (project.folded && !project.top && (project.path in setup.folded) != (project.path in toggled)) {
				onToggle(project.path) // or it would be folded once it goes on top
			}
		}

		LazyColumn(state = place, contentPadding = room) {
			items(rows, key = { it.item.key }, contentType = { it.item::class }) { node ->
				when (val item = node.item) {
					is TreeItem.Project -> ProjectRow(item, node, setup, onFold = { fold(item) }, onAdd = { actions.start(item.path) }) {
						val onTop = rows.mapNotNull { it.item as? TreeItem.Project }.filter { it.top && !it.part }.map { it.path }

						actions.menu = actions.of(item, onTop.filter { it in setup.projects })
					}

					is TreeItem.Worktree -> WorktreeRow(item.workspace, node, setup, onAdd = { actions.start(item.workspace) }) {
						actions.menu = actions.of(item.workspace)
					}

					is TreeItem.Leaf -> SessionRow(item.session, node, setup, now, onOpen) {
						actions.menu = Menu(item.session.name, actions.of(item.session))
					}

					is TreeItem.Started -> TreeRow(node, pandoColors().line) { Faint(item.text, Modifier.padding(start = 4.dp)) }

					is TreeItem.More -> TreeRow(node, pandoColors().line, onClick = { onToggle(item.key) }) {
						Spacer(Modifier.width(LEVEL))
						Faint("${item.count} more ${item.things}${if (item.count == 1) "" else "s"}")
					}
				}
			}

			item { Spacer(Modifier.size(88.dp)) } // what floats at the bottom covers no row
		}
	}
}

/** The session of a [machine] that waits for the user the longest, blocked ones first, and how many more there are (alarms in internal/ui). */
@Composable
private fun WaitingButton(machine: Machine, onOpen: (String) -> Unit) {
	val order = listOf(SessionState.BLOCKED, SessionState.LIMIT, SessionState.EXITED, SessionState.DONE)
	val waiting = machine.sessions.filter { it.state in order && machine.setup.harness(it) }
	val calling = waiting.sortedWith(compareBy({ order.indexOf(it.state) }, { it.updated }))
	val first = calling.firstOrNull() ?: return
	val more = if (calling.size > 1) " +${calling.size - 1}" else ""

	ExtendedFloatingActionButton(
		onClick = { onOpen(first.id) },
		containerColor = pandoColors().of(first),
		contentColor = MaterialTheme.colorScheme.surface,
	) {
		Text("${first.state.mark} ${first.name}$more", maxLines = 1, overflow = TextOverflow.Ellipsis)
	}
}
