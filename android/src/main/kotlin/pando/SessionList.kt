package pando

import android.text.format.DateUtils
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Badge
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

/** Every session of a machine: first those that wait for the user, then each project's, then the ones asleep. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SessionList(
	remote: Remote,
	place: LazyListState,
	onOpen: (String) -> Unit,
	onHost: (String) -> Unit,
) {
	val host = remote.host
	val sessions = remote.sessions
	var naming by rememberSaveable { mutableStateOf(host.isEmpty()) }
	var showsAsleep by rememberSaveable { mutableStateOf(false) }

	val now by produceState(System.currentTimeMillis()) {
		while (true) {
			delay(DateUtils.MINUTE_IN_MILLIS)
			value = System.currentTimeMillis()
		}
	}

	Scaffold(
		topBar = {
			TopAppBar(
				title = { Text("Sessions") },
				actions = {
					TextButton(onClick = { naming = true }) {
						Text(host.ifEmpty { "Machine" })
					}
				},
			)
		},
		snackbarHost = { SnackbarHost(remote.messages) },
	) { room ->
		val (asleep, awake) = sessions.orEmpty().partition { it.state == State.ASLEEP }
		val (waiting, others) = awake.partition { it.state.waits }
		val projects = others.groupBy { it.workspace.project }.toSortedMap()

		LazyColumn(state = place, contentPadding = room) {
			if (remote.lost != null) {
				item { Lost(remote) }
			} else if (sessions == null && host.isNotEmpty()) {
				item { LinearProgressIndicator(Modifier.fillParentMaxWidth()) }
			}

			section("Waiting for you", waiting.sortedBy { it.state }, now, onOpen)

			for ((project, list) in projects) {
				section(project, list, now, onOpen)
			}

			if (asleep.isNotEmpty()) {
				item {
					ListItem(
						headlineContent = { Text("${asleep.size} asleep") },
						trailingContent = { Text(if (showsAsleep) "Hide" else "Show") },
						modifier = Modifier.clickable { showsAsleep = !showsAsleep },
					)
				}
			}

			if (showsAsleep) {
				section("Asleep", asleep.sortedByDescending { it.updated }, now, onOpen)
			}
		}
	}

	if (naming) {
		HostDialog(
			host = host,
			onDismiss = { naming = false },
			onHost = {
				naming = false
				onHost(it)
			},
		)
	}
}

/** The rows of [list] under [title], none for an empty one. */
private fun LazyListScope.section(title: String, list: List<Session>, now: Long, onOpen: (String) -> Unit) {
	if (list.isEmpty()) {
		return
	}

	item {
		Text(
			text = title,
			color = MaterialTheme.colorScheme.primary,
			style = MaterialTheme.typography.titleSmall,
			modifier = Modifier.padding(start = 16.dp, top = 16.dp, bottom = 4.dp),
		)
	}

	items(list, key = { "$title ${it.id}" }) { session ->
		SessionRow(session, title, now, onOpen)
	}
}

@Composable
private fun SessionRow(session: Session, title: String, now: Long, onOpen: (String) -> Unit) {
	val facts = listOf(
		session.state.label.takeIf { session.state.waits },
		session.workspace.project.takeIf { it != title },
		session.workspace.branch,
		session.host,
	)
	val about = facts.filterNot { it.isNullOrEmpty() }.joinToString(" · ")

	ListItem(
		headlineContent = { Text(session.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
		supportingContent = if (about.isEmpty()) null else ({ Text(about, maxLines = 1, overflow = TextOverflow.Ellipsis) }),
		leadingContent = { Mark(session.state) },
		trailingContent = { Text(age(session.updated, now)) },
		modifier = Modifier.clickable { onOpen(session.id) },
	)
}

private fun age(time: Long, now: Long): String {
	if (now - time < DateUtils.MINUTE_IN_MILLIS) {
		return "now"
	}

	return DateUtils.getRelativeTimeSpanString(time, now, DateUtils.MINUTE_IN_MILLIS, DateUtils.FORMAT_ABBREV_RELATIVE).toString()
}

/** A session's state as a dot, a ring while it works, in the colors of the TUI (internal/ui/theme.go): a phone's own may all be gray. */
@Composable
private fun Mark(state: State) {
	val dark = isSystemInDarkTheme()

	val color = when (state) {
		State.BLOCKED, State.EXITED -> if (dark) Color(0xfff48771) else Color(0xffbc000a)
		State.LIMIT, State.RUNNING -> if (dark) Color(0xffd1ab00) else Color(0xff925500)
		State.DONE, State.FLAG -> if (dark) Color(0xffbb95df) else Color(0xff862f95)
		State.IDLE, State.ASLEEP -> MaterialTheme.colorScheme.outlineVariant
	}

	Box(
		contentAlignment = Alignment.Center,
		modifier = Modifier
			.size(24.dp)
			.semantics { contentDescription = state.label },
	) {
		if (state == State.RUNNING) {
			Ring(color)
		} else {
			Badge(Modifier.size(10.dp), containerColor = color)
		}
	}
}

/** A ring that turns in steps, as one that turns smoothly has the phone draw all the time the list is looked at. */
@Composable
private fun Ring(color: Color) {
	val turn by produceState(0f) {
		while (true) {
			val now = withFrameMillis { it } // none comes while the app is not seen

			value = now / 125 % 8 * 45f
			delay(125 - now % 125) // all the rings in one frame
		}
	}

	Canvas(
		Modifier
			.size(14.dp)
			.graphicsLayer { rotationZ = turn },
	) {
		drawArc(color, startAngle = 0f, sweepAngle = 270f, useCenter = false, style = Stroke(2.dp.toPx()))
	}
}

/** That the machine is out of reach, and why, while the phone tries again. */
@Composable
fun Lost(remote: Remote) {
	ListItem(
		headlineContent = { Text("No connection to ${remote.host}") },
		supportingContent = { Text(remote.lost.orEmpty()) },
		trailingContent = { CircularProgressIndicator(Modifier.size(24.dp)) },
		colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.errorContainer),
	)
}

@Composable
private fun HostDialog(host: String, onDismiss: () -> Unit, onHost: (String) -> Unit) {
	var name by remember { mutableStateOf(host) }

	AlertDialog(
		onDismissRequest = onDismiss,
		title = { Text("Machine") },
		text = {
			OutlinedTextField(
				value = name,
				onValueChange = { name = it.trim() },
				label = { Text("Its name in Tailscale") },
				singleLine = true,
				keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
			)
		},
		confirmButton = {
			TextButton(onClick = { onHost(name) }, enabled = name.isNotEmpty()) {
				Text("Connect")
			}
		},
	)
}
