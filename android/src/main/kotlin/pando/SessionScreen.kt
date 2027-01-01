package pando

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.rememberScrollableState
import androidx.compose.foundation.gestures.scrollable
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.text.selection.rememberSelectionState
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SmallFloatingActionButton
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.takeOrElse
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import androidx.core.graphics.toColorInt

/**
 * The text of a session that takes the phone's size, and the largest in one that
 * keeps its own. The font is Adwaita Mono, as Android's own has none of the
 * lines and marks agents draw, and what fills in for them is of other widths.
 */
private val TEXT = TextStyle(
	fontFamily = FontFamily(Font(R.font.mono)),
	fontSize = 12.sp,
	lineHeight = 1.25.em,
	lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Center, LineHeightStyle.Trim.None),
)

private val BAR_HEIGHT = 64.dp

/** A session: its screen as the daemon draws it. */
@Composable
fun SessionScreen(session: Session, remote: Remote, onOpen: (String?) -> Unit) {
	val view = remember { SessionView(session.id, remote) }

	WhileShown(view) {
		view.follow()
	}

	Scaffold(
		topBar = { Bar(session, view, onOpen) },
		snackbarHost = { SnackbarHost(remote.messages) },
	) { room ->
		Column(Modifier.padding(room)) {
			if (remote.lost != null) {
				Lost(remote)
			}

			Terminal(session, view, Modifier.weight(1f))
		}
	}
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Bar(session: Session, view: SessionView, onOpen: (String?) -> Unit) {
	val place = listOf(session.state.label, session.workspace.project, session.workspace.branch, session.host)
	val colors = MaterialTheme.colorScheme

	TopAppBar(
		expandedHeight = BAR_HEIGHT,
		title = {
			Column {
				Text(
					text = session.name,
					maxLines = 1,
					overflow = TextOverflow.Ellipsis,
					style = MaterialTheme.typography.titleMedium,
				)

				Text(
					text = place.filter { it.isNotEmpty() }.joinToString(" · "),
					maxLines = 1,
					overflow = TextOverflow.Ellipsis,
					style = MaterialTheme.typography.bodySmall,
				)
			}
		},
		navigationIcon = {
			IconButton(onClick = { onOpen(null) }) {
				Icon(painterResource(R.drawable.arrow_back), "Back")
			}
		},
		actions = {
			IconToggleButton(
				checked = view.fits,
				onCheckedChange = { view.fits = !view.fits }, // a second tap can come before the first one is drawn
				colors = IconButtonDefaults.iconToggleButtonColors(
					checkedContainerColor = colors.secondaryContainer,
					checkedContentColor = colors.onSecondaryContainer,
				),
			) {
				Icon(painterResource(R.drawable.smartphone), "Fit to this phone")
			}
		},
	)
}

/** The session's screen, its last row at the bottom: in the phone's size, or in its own made as small as the phone is wide. */
@Composable
private fun Terminal(session: Session, view: SessionView, modifier: Modifier) {
	val palette = paletteOf(session)
	val density = LocalDensity.current
	val measurer = rememberTextMeasurer()
	val selection = rememberSelectionState()
	val selecting = selection.selectedTexts.isNotEmpty()

	val hundred = remember(measurer, density) {
		measurer.measure("0".repeat(100), TEXT, softWrap = false).size.width // of a hundred columns
	}

	/** The height of a row, a pixel less than its text: Android leaves the last one without a background, which would show as a line. */
	fun rowOf(style: TextStyle) = measurer.measure("0", style).size.height - 1

	BoxWithConstraints(
		modifier
			.fillMaxWidth()
			.background(palette.paper)
			.clipToBounds()
			.padding(horizontal = 4.dp),
	) {
		val width = constraints.maxWidth
		val height = constraints.maxHeight

		SideEffect {
			view.room = IntSize(width * 100 / hundred, height / rowOf(TEXT))
		}

		val screen = held(view.screen, selecting) ?: return@BoxWithConstraints
		val scale = minOf(1f, width * 100f / (screen.size.width * hundred))
		val style = remember(scale, palette) { TEXT.copy(color = palette.ink, fontSize = TEXT.fontSize * scale) }
		val row = remember(measurer, style, density) { rowOf(style) }
		val top = screen.lines.size * row - height // what is above it, 0 and less when all of it is in sight

		SelectionContainer(state = selection) {
			Column(
				Modifier
					.scrolling(row.toFloat(), view::scroll)
					.fillMaxSize()
					.wrapContentHeight(Alignment.Top, unbounded = true)
					.offset { IntOffset(0, -top) },
			) {
				for ((y, line) in screen.lines.withIndex()) {
					key(screen.top + y) {
						TextRow(line, screen.size.width, if (y == screen.cursor) screen.cursorX else -1, palette, style, row)
					}
				}
			}
		}

		if (view.back > 0) {
			SmallFloatingActionButton(
				onClick = view::live,
				modifier = Modifier
					.align(Alignment.BottomEnd)
					.padding(8.dp),
			) {
				Icon(painterResource(R.drawable.arrow_downward), "To the end")
			}
		}
	}
}

/** The [screen], as it was when a part of it was selected: a row that changes clears the selection. */
@Composable
private fun held(screen: Screen?, selecting: Boolean): Screen? {
	val then = remember(selecting) { screen }

	return if (selecting) then else screen
}

/** A row of a screen of [columns], [height] pixels high, its cursor in column [cursor], -1 for none. It is drawn anew when it changes. */
@Composable
private fun TextRow(
	line: String,
	columns: Int,
	cursor: Int,
	palette: Palette,
	style: TextStyle,
	height: Int,
) {
	val text = remember(line, columns, cursor, palette) {
		buildAnnotatedString {
			val drawn = styled(line, columns, palette)

			append(drawn)

			if (cursor >= 0) {
				val start = offsetOf(drawn, cursor)
				val end = offsetOf(drawn, cursor + 1)
				val under = drawn.spanStyles.find { start in it.start..<it.end }?.item ?: SpanStyle()

				val turned = SpanStyle(
					color = under.background.takeOrElse { palette.paper },
					background = under.color.takeOrElse { palette.ink },
				)

				append(" ".repeat(maxOf(0, end - length)))
				addStyle(turned, start, end)
			}
		}
	}

	BasicText(
		text = text,
		style = style,
		softWrap = false,
		modifier = Modifier
			.fillMaxWidth()
			.height(with(LocalDensity.current) { height.toDp() })
			.graphicsLayer(), // or a row that changes has all of them drawn anew
	)
}

/** Calls [onScroll] for every [step] pixels a finger moved, more than 0 for down, which goes back. */
@Composable
private fun Modifier.scrolling(step: Float, onScroll: (Int) -> Unit): Modifier {
	var moved by remember { mutableFloatStateOf(0f) }

	val state = rememberScrollableState { delta ->
		moved += delta

		val steps = (moved / step).toInt()

		if (steps != 0) {
			moved -= steps * step
			onScroll(steps)
		}

		delta
	}

	return scrollable(state, Orientation.Vertical)
}

/** The colors the session's terminal has where it was opened, else the phone's own. */
@Composable
private fun paletteOf(session: Session): Palette {
	val colors = MaterialTheme.colorScheme

	return remember(session.fg, session.bg, colors) {
		val ink = colorOf(session.fg) ?: colors.onSurface
		val paper = colorOf(session.bg) ?: colors.surface

		Palette(ink, paper, if (paper.luminance() > 0.5f) LIGHT else DARK)
	}
}

/** A color as #rrggbb, null for none and for the other forms a script may give a session. */
private fun colorOf(text: String): Color? = runCatching { Color(text.toColorInt()) }.getOrNull()
