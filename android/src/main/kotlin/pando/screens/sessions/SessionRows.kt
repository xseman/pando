package pando.screens.sessions

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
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
import pando.R
import pando.data.Session
import pando.data.SessionState
import pando.data.Setup
import pando.data.Workspace
import pando.data.hostOf
import pando.theme.TERMINAL_TEXT
import pando.theme.pandoColors

/** The marks a working session's goes through, each for so many milliseconds (spinFrames in internal/ui). */
private val SPIN = listOf("⠴", "⠦", "⠖", "⠲")
private const val SPIN_STEP = 150

/** A project, or what it has on a host: folded, its most urgent session's mark and how many there are. */
@Composable
fun ProjectRow(
	project: TreeItem.Project,
	node: TreeNode,
	setup: Setup,
	onFold: () -> Unit,
	onAdd: () -> Unit,
	onActions: () -> Unit,
) {
	val quiet = MaterialTheme.colorScheme.onSurfaceVariant
	val line = lineOf(project.host, setup)
	val urgent = project.sessions.minByOrNull { it.rank }.takeIf { project.folded }
	val calling = project.sessions.find { it.state.calls }.takeIf { project.folded } // one may though another works

	TreeRow(
		node = node,
		line = line,
		tint = if (calling == null) Color.Transparent else pandoColors().under(calling.state),
		onClick = onFold,
		onActions = onActions.takeIf { project.path.isNotEmpty() },
	) {
		if (urgent != null) {
			StateMark(urgent, pandoColors().of(urgent))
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
				Text(" │ ", color = pandoColors().line)
				Text(project.host, color = line, fontWeight = FontWeight.Bold, maxLines = 1)

				if (setup.hosts.none { it.name == project.host && it.connected }) {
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
			AddButton(project.name, onAdd)
		}
	}
}

@Composable
fun WorktreeRow(workspace: Workspace, node: TreeNode, setup: Setup, onActions: () -> Unit) {
	TreeRow(node, lineOf(hostOf(workspace.path), setup), onClick = onActions, onActions = onActions) {
		Icon(
			painter = painterResource(R.drawable.fork),
			contentDescription = "Worktree",
			tint = MaterialTheme.colorScheme.onSurfaceVariant,
			modifier = Modifier
				.size(LEVEL)
				.padding(3.dp),
		)

		Faint(workspace.name, Modifier.padding(end = 16.dp))
	}
}

/** A session: its mark and name, then the profile it runs in, unless that is the usual one, and its state or how long it rests. */
@Composable
fun SessionRow(
	session: Session,
	node: TreeNode,
	setup: Setup,
	now: Long,
	onOpen: (String) -> Unit,
	onActions: () -> Unit,
) {
	val signs = pandoColors()
	val quiet = MaterialTheme.colorScheme.onSurfaceVariant
	val word = session.word(now)
	val sign = if (session.state == SessionState.EXITED) signs.error else signs.of(session) // beside its exit code only: alone it would pass for one that waits

	TreeRow(
		node = node,
		line = lineOf(hostOf(session.workspace.path), setup),
		tint = signs.under(session.state),
		onClick = { onOpen(session.id) },
		onActions = onActions,
	) {
		StateMark(session, sign)

		Text(
			text = session.name,
			color = if (session.state == SessionState.ASLEEP) quiet else Color.Unspecified,
			fontWeight = if (session.state.calls) FontWeight.Bold else null,
			maxLines = 1,
			overflow = TextOverflow.Ellipsis,
			modifier = Modifier.weight(1f),
		)

		val profile = setup.profileOf(session)?.name.takeIf { session.state != SessionState.ASLEEP }

		Text(
			text = listOf(profile, session.mode).filter { !it.isNullOrEmpty() }.joinToString("") { "$it · " },
			color = quiet,
			maxLines = 1,
			style = MaterialTheme.typography.bodySmall,
			modifier = Modifier.padding(start = 8.dp),
		)

		if (session.flagged && session.state != SessionState.FLAG) {
			Glyph(listOf(SessionState.FLAG.mark), signs.attention)
		}

		if (session.state.calls) {
			Text(
				text = word,
				color = MaterialTheme.colorScheme.surface,
				style = MaterialTheme.typography.labelMedium,
				modifier = Modifier
					.padding(end = 16.dp)
					.background(sign, MaterialTheme.shapes.extraSmall)
					.padding(horizontal = 6.dp, vertical = 2.dp),
			)
		} else {
			Text(
				text = word,
				color = if (session.state == SessionState.RUNNING) sign else quiet,
				style = MaterialTheme.typography.bodySmall,
				modifier = Modifier.padding(end = 16.dp),
			)
		}
	}
}

/** The color of the tree's lines to what is on [host], its own one. */
@Composable
private fun lineOf(host: String, setup: Setup): Color =
	if (host.isEmpty()) pandoColors().line else pandoColors().host(setup.hosts.indexOfFirst { it.name == host })

/** The mark of a [session]'s state in [color], which goes round while it works. */
@Composable
private fun StateMark(session: Session, color: Color) {
	val spins = session.state == SessionState.RUNNING && session.works

	val turn by produceState(0, spins) {
		while (spins) {
			val now = withFrameMillis { it } // none comes while the app is not seen

			value = (now / SPIN_STEP % SPIN.size).toInt()
			delay(SPIN_STEP - now % SPIN_STEP) // all the marks in one frame
		}
	}

	Glyph(
		glyphs = if (spins) SPIN else listOf(session.state.mark),
		color = color,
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
	val drawn = remember(measurer, glyphs) { glyphs.map { measurer.measure(it, TERMINAL_TEXT.copy(fontSize = 16.sp)) } }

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
fun Faint(text: String, modifier: Modifier = Modifier) {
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
private fun AddButton(where: String, onAdd: () -> Unit) {
	IconButton(onClick = onAdd, modifier = Modifier.height(ROW_HEIGHT)) {
		Icon(
			painter = painterResource(R.drawable.add),
			contentDescription = "New session in $where",
			tint = MaterialTheme.colorScheme.onSurfaceVariant,
			modifier = Modifier.size(20.dp),
		)
	}
}
