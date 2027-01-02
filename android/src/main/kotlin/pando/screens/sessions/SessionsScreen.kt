package pando.screens.sessions

import android.text.format.DateUtils
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusTarget
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import pando.R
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
	val query = viewModel.query
	val results = remember(query) { LazyListState() } // each from its top, and the list stays where it was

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
		modifier = Modifier
			.focusTarget() // or what nobody has yet goes to the search, and opens the keyboard
			.imePadding(),
		topBar = {
			// the rows pass under it
			Surface {
				Column(Modifier.windowInsetsPadding(TopAppBarDefaults.windowInsets)) {
					SearchField(viewModel.search, viewModel.host, onGo = viewModel::openFound, onMachine = viewModel::pickMachine)

					if (lost != null) {
						ConnectionLost(viewModel.host, lost)
					} else if (machine == null && viewModel.host.isNotEmpty()) {
						LinearProgressIndicator(Modifier.fillMaxWidth())
					}
				}
			}
		},
		floatingActionButton = {
			if (query.isEmpty()) {
				WaitingButton(viewModel.waiting, viewModel::open)
			}
		},
		snackbarHost = { SnackbarHost(snackbar) },
	) { room ->
		val setup = machine?.setup ?: return@Scaffold

		LazyColumn(state = if (query.isEmpty()) place else results, contentPadding = room) {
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

					is TreeItem.Worktree -> WorktreeRow(item.workspace, node, setup) { viewModel.ask(item.workspace) }

					is TreeItem.Leaf -> SessionRow(item.session, node, setup, now, viewModel::open) { viewModel.ask(item.session) }

					is TreeItem.Started -> TreeRow(node, pandoColors().line) { Faint(item.text, Modifier.padding(start = 4.dp)) }

					is TreeItem.More -> TreeRow(node, pandoColors().line, onClick = { viewModel.toggle(item.key) }) {
						Spacer(Modifier.width(LEVEL))
						Faint("${item.count} more ${item.things}${if (item.count == 1) "" else "s"}")
					}
				}
			}

			if (viewModel.rows.isEmpty()) {
				item {
					Faint(if (query.isEmpty()) "No projects. On the machine, pando DIR adds one." else "No results", Modifier.padding(start = 32.dp))
				}
			}

			item { Spacer(Modifier.size(88.dp)) } // what floats at the bottom covers no row
		}
	}
}

/** What the list is searched for, [onGo] what to do with what that found, and beside it the machine of the list. */
@Composable
private fun SearchField(search: TextFieldState, host: String, onGo: () -> Unit, onMachine: () -> Unit) {
	val container = MaterialTheme.colorScheme.surfaceContainerHigh

	BackHandler(enabled = search.text.isNotEmpty(), onBack = search::clearText)

	TextField(
		state = search,
		placeholder = { Text("Search sessions") },
		leadingIcon = { Icon(painterResource(R.drawable.search), contentDescription = null) },
		trailingIcon = {
			if (search.text.isEmpty()) {
				TextButton(onClick = onMachine) {
					Text(host.ifEmpty { "Machine" })
				}
			} else {
				IconButton(onClick = search::clearText) {
					Icon(painterResource(R.drawable.close), "Clear")
				}
			}
		},
		lineLimits = TextFieldLineLimits.SingleLine,
		keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, imeAction = ImeAction.Go),
		onKeyboardAction = { onGo() },
		shape = CircleShape,
		colors = TextFieldDefaults.colors(
			focusedContainerColor = container,
			unfocusedContainerColor = container,
			focusedIndicatorColor = Color.Transparent,
			unfocusedIndicatorColor = Color.Transparent,
		),
		modifier = Modifier
			.fillMaxWidth()
			.padding(horizontal = 16.dp, vertical = 8.dp),
	)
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
