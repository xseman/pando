package pando

import android.text.format.DateUtils
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay

/** How far a level of the tree is from the one it hangs on. */
private val LEVEL = 20.dp

/** The marks a working session's goes through, each for so many milliseconds (spinFrames in internal/ui). */
private val SPIN = listOf("⠴", "⠦", "⠖", "⠲")
private const val SPIN_STEP = 150

/** What a machine has, as Sessions of the TUI lists it: its projects over their worktrees and sessions, and what calls the user. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SessionList(
	remote: Remote,
	actions: Actions,
	place: LazyListState,
	toggled: Set<String>,
	onToggle: (String) -> Unit,
	onOpen: (String) -> Unit,
	onMachine: () -> Unit,
) {
	val sessions = remote.sessions
	val workspaces = remote.workspaces
	val setup = remote.setup

	val rows = remember(sessions, workspaces, setup, toggled) {
		if (sessions == null || setup == null) emptyList() else treeOf(sessions, workspaces, setup, toggled)
	}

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

	fun fold(project: Row.Project) {
		onToggle(project.key)

		if (project.folded && !project.top && (project.path in setup?.folded.orEmpty()) != (project.path in toggled)) {
			onToggle(project.path) // or it would be folded once it goes on top
		}
	}

	Scaffold(
		topBar = {
			Column {
				TopAppBar(
					title = { Text("Sessions") },
					actions = {
						TextButton(onClick = onMachine) {
							Text(remote.host.ifEmpty { "Machine" })
						}
					},
				)

				if (remote.lost != null) {
					Lost(remote)
				} else if (sessions == null && remote.host.isNotEmpty()) {
					LinearProgressIndicator(Modifier.fillMaxWidth())
				}
			}
		},
		floatingActionButton = { Calling(sessions.orEmpty().filter { setup?.harness(it) == true }, onOpen) },
		snackbarHost = { SnackbarHost(remote.messages) },
	) { room ->
		LazyColumn(state = place, contentPadding = room) {
			items(rows, key = { it.row.key }, contentType = { it.row::class }) { placed ->
				when (val row = placed.row) {
					is Row.Project -> ProjectRow(row, placed, setup, onFold = { fold(row) }, onAdd = { actions.start(row.path) }) {
						val onTop = rows.mapNotNull { it.row as? Row.Project }.filter { it.top && !it.part }.map { it.path }

						actions.menu = actions.of(row, onTop.filter { it in setup?.projects.orEmpty() })
					}

					is Row.Worktree -> WorktreeRow(row.workspace, placed, setup, onAdd = { actions.start(row.workspace) }) {
						actions.menu = actions.of(row.workspace)
					}

					is Row.Leaf -> SessionRow(row.session, placed, setup, now, onOpen) {
						actions.menu = Menu(row.session.name, actions.of(row.session))
					}

					is Row.Started -> TreeRow(placed, signs().line) { Faint(row.text, Modifier.padding(start = 4.dp)) }

					is Row.More -> TreeRow(placed, signs().line, onClick = { onToggle(row.key) }) {
						Spacer(Modifier.width(LEVEL))
						Faint("${row.count} more ${row.things}${if (row.count == 1) "" else "s"}")
					}
				}
			}

			item { Spacer(Modifier.size(88.dp)) } // what floats at the bottom covers no row
		}
	}
}

/** The session that waits for the user the longest, blocked ones first, and how many more there are (alarms in internal/ui). */
@Composable
private fun Calling(sessions: List<Session>, onOpen: (String) -> Unit) {
	val order = listOf(State.BLOCKED, State.LIMIT, State.EXITED, State.DONE)
	val calling = sessions.filter { it.state in order }.sortedWith(compareBy({ order.indexOf(it.state) }, { it.updated }))
	val first = calling.firstOrNull() ?: return
	val more = if (calling.size > 1) " +${calling.size - 1}" else ""

	ExtendedFloatingActionButton(
		onClick = { onOpen(first.id) },
		containerColor = signs().of(first),
		contentColor = MaterialTheme.colorScheme.surface,
	) {
		Text("${first.state.mark} ${first.name}$more", maxLines = 1, overflow = TextOverflow.Ellipsis)
	}
}

/** A project, or what it has on a host: folded, its most urgent session's mark and how many there are. */
@Composable
private fun ProjectRow(
	project: Row.Project,
	placed: Placed,
	setup: Setup?,
	onFold: () -> Unit,
	onAdd: () -> Unit,
	onActions: () -> Unit,
) {
	val signs = signs()
	val quiet = MaterialTheme.colorScheme.onSurfaceVariant
	val host = setup?.hosts?.indexOfFirst { it.name == project.host } ?: -1
	val urgent = project.sessions.minByOrNull { it.rank }.takeIf { project.folded }
	val calling = project.sessions.find { it.state.calls }.takeIf { project.folded } // one may though another works

	TreeRow(
		placed = placed,
		line = if (project.host.isEmpty()) signs.line else signs.host(host),
		tint = if (calling == null) Color.Transparent else signs.under(calling.state),
		onClick = onFold,
		onActions = onActions.takeIf { project.path.isNotEmpty() },
	) {
		if (urgent != null) {
			Mark(urgent)
		} else {
			Spacer(Modifier.width(LEVEL))
		}

		Row(Modifier.weight(1f), verticalAlignment = Alignment.CenterVertically) {
			Text(
				text = project.name,
				color = if (project.part || project.dozes) quiet else Color.Unspecified,
				fontWeight = if (project.part || project.dozes) null else FontWeight.Bold,
				maxLines = 1,
				overflow = TextOverflow.Ellipsis,
				modifier = Modifier.weight(1f, fill = false),
			)

			if (project.host.isNotEmpty()) {
				Text(" │ ", color = signs.line)
				Text(project.host, color = signs.host(host), fontWeight = FontWeight.Bold, maxLines = 1)

				if (setup?.hosts?.getOrNull(host)?.connected != true) {
					Faint(" offline")
				}
			}

			if (project.folded && project.sessions.isNotEmpty()) {
				Faint("  ${project.sessions.size}")
			} else if (project.branch.isNotEmpty()) {
				Glyph(listOf("⌂"), quiet, Modifier.padding(start = 8.dp))
				Faint(project.branch, Modifier.weight(1f, fill = false))
			}
		}

		if (project.pinned) {
			Icon(painterResource(R.drawable.keep), "Pinned", Modifier.size(16.dp), tint = quiet)
		}

		if (project.path.isNotEmpty()) {
			Add(project.name, onAdd)
		}
	}
}

@Composable
private fun WorktreeRow(workspace: Workspace, placed: Placed, setup: Setup?, onAdd: () -> Unit, onActions: () -> Unit) {
	TreeRow(placed, lineOf(workspace, setup), onClick = onActions, onActions = onActions) {
		Icon(
			painter = painterResource(R.drawable.fork),
			contentDescription = "Worktree",
			tint = MaterialTheme.colorScheme.onSurfaceVariant,
			modifier = Modifier
				.size(LEVEL)
				.padding(3.dp),
		)

		Faint(workspace.name, Modifier.weight(1f))
		Add(workspace.name, onAdd)
	}
}

/** A session: its mark and name, then the profile it runs in, unless that is the usual one, and its state or how long it rests. */
@Composable
private fun SessionRow(
	session: Session,
	placed: Placed,
	setup: Setup?,
	now: Long,
	onOpen: (String) -> Unit,
	onActions: () -> Unit,
) {
	val signs = signs()
	val quiet = MaterialTheme.colorScheme.onSurfaceVariant
	val word = session.word(now)

	TreeRow(
		placed = placed,
		line = lineOf(session.workspace, setup),
		tint = signs.under(session.state),
		onClick = { onOpen(session.id) },
		onActions = onActions,
	) {
		Mark(session)

		Text(
			text = session.name,
			color = if (session.state == State.ASLEEP) quiet else Color.Unspecified,
			fontWeight = if (session.state.calls) FontWeight.Bold else null,
			maxLines = 1,
			overflow = TextOverflow.Ellipsis,
			modifier = Modifier.weight(1f),
		)

		val profile = setup?.profileOf(session)?.name.takeIf { session.state != State.ASLEEP }

		Faint("  " + listOf(profile, session.mode).filter { !it.isNullOrEmpty() }.joinToString(" · "))

		if (session.flagged && session.state != State.FLAG) {
			Glyph(listOf(State.FLAG.mark), signs.attention)
		}

		if (session.state.calls) {
			Text(
				text = word,
				color = MaterialTheme.colorScheme.surface,
				style = MaterialTheme.typography.labelMedium,
				modifier = Modifier
					.padding(start = 8.dp, end = 16.dp)
					.background(signs.of(session), MaterialTheme.shapes.extraSmall)
					.padding(horizontal = 6.dp, vertical = 2.dp),
			)
		} else {
			Text(
				text = word,
				color = if (session.state == State.RUNNING) signs.of(session) else quiet,
				style = MaterialTheme.typography.bodySmall,
				modifier = Modifier.padding(start = 8.dp, end = 16.dp),
			)
		}
	}
}

/** The color of the tree's lines to [workspace]: a host's own. */
@Composable
private fun lineOf(workspace: Workspace, setup: Setup?): Color {
	val host = hostOf(workspace.path)

	return if (host.isEmpty()) signs().line else signs().host(setup?.hosts?.indexOfFirst { it.name == host } ?: 0)
}

/** A row that hangs on the lines of the tree before it. */
@Composable
private fun TreeRow(
	placed: Placed,
	line: Color,
	tint: Color = Color.Transparent,
	onClick: (() -> Unit)? = null,
	onActions: (() -> Unit)? = null,
	content: @Composable RowScope.() -> Unit,
) {
	val above = signs().line
	val touch = if (onClick == null) Modifier else Modifier.combinedClickable(onLongClickLabel = "Actions", onLongClick = onActions, onClick = onClick)

	Row(
		verticalAlignment = Alignment.CenterVertically,
		modifier = Modifier
			.padding(top = if (placed.depth < 0 && (placed.row as? Row.Project)?.part != true) 8.dp else 0.dp)
			.fillMaxWidth()
			.background(tint)
			.then(touch)
			.heightIn(min = if (placed.row is Row.Started) 32.dp else 48.dp)
			.drawBehind { tree(placed, line, above) }
			.padding(start = 12.dp + LEVEL * (placed.depth + 1)),
		content = content,
	)
}

/**
 * Draws the lines of the tree by a row: those that go past it, the one it hangs on, and for a heading the one that starts under it. To
 * a host's part leads one from [above].
 */
private fun DrawScope.tree(placed: Placed, color: Color, above: Color) {
	fun x(level: Int) = (22.dp + LEVEL * level).toPx()

	fun down(level: Int, from: Float, to: Float, ink: Color = color) {
		drawLine(ink, Offset(x(level), from), Offset(x(level), to), 1.dp.toPx())
	}

	val middle = size.height / 2

	if (placed.depth < 0) {
		val part = placed.row is Row.Project && placed.row.part
		val open = placed.on and 1 != 0

		if (part) {
			down(0, 0f, middle, above)
		}

		if (open) {
			down(0, middle, size.height)
		}

		if (open || part) {
			drawCircle(color, 3.dp.toPx(), Offset(x(0), middle))
		}

		return
	}

	for (level in 0..placed.depth) {
		val goesOn = placed.on shr level and 1 != 0

		if (goesOn || level == placed.depth) {
			down(level, 0f, if (goesOn) size.height else middle)
		}
	}

	drawLine(color, Offset(x(placed.depth), middle), Offset(x(placed.depth) + 10.dp.toPx(), middle), 1.dp.toPx())
}

/** The mark of a [session]'s state, which goes round while it works. */
@Composable
private fun Mark(session: Session) {
	val spins = session.state == State.RUNNING && session.works

	val turn by produceState(0, spins) {
		while (spins) {
			val now = withFrameMillis { it } // none comes while the app is not seen

			value = (now / SPIN_STEP % SPIN.size).toInt()
			delay(SPIN_STEP - now % SPIN_STEP) // all the marks in one frame
		}
	}

	Glyph(
		glyphs = if (spins) SPIN else listOf(session.state.mark),
		color = signs().of(session),
		modifier = Modifier.semantics { contentDescription = session.state.label },
		turn = { turn },
	)
}

/** One of [glyphs] of the TUI, that of the [turn], in a column as wide as a level of the tree. */
@Composable
private fun Glyph(
	glyphs: List<String>,
	color: Color,
	modifier: Modifier = Modifier,
	turn: () -> Int = { 0 },
) {
	val measurer = rememberTextMeasurer()
	val drawn = remember(measurer, glyphs) { glyphs.map { measurer.measure(it, TEXT.copy(fontSize = 16.sp)) } }

	Spacer(
		modifier
			.size(LEVEL)
			.drawBehind {
				val glyph = drawn[turn() % drawn.size]

				drawText(glyph, color, Offset((size.width - glyph.size.width) / 2, (size.height - glyph.size.height) / 2))
			},
	)
}

@Composable
private fun Faint(text: String, modifier: Modifier = Modifier) {
	Text(
		text = text,
		color = MaterialTheme.colorScheme.onSurfaceVariant,
		maxLines = 1,
		overflow = TextOverflow.Ellipsis,
		style = MaterialTheme.typography.bodyMedium,
		modifier = modifier,
	)
}

@Composable
private fun Add(where: String, onAdd: () -> Unit) {
	IconButton(onClick = onAdd) {
		Icon(painterResource(R.drawable.add), "New session in $where", tint = MaterialTheme.colorScheme.onSurfaceVariant)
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
