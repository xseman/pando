package pando.screens.terminal

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.rememberScrollableState
import androidx.compose.foundation.gestures.scrollable
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.text.selection.SelectionState
import androidx.compose.foundation.text.selection.rememberSelectionState
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ScaffoldDefaults
import androidx.compose.material3.SmallFloatingActionButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.takeOrElse
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.graphics.toColorInt
import kotlinx.coroutines.flow.drop
import pando.R
import pando.data.Frame
import pando.data.Input
import pando.data.Picture
import pando.data.Session
import pando.data.offsetOf
import pando.theme.TERMINAL_TEXT

/**
 * The [frame] a [session] shows with its [pictures], its last row at the bottom: in the phone's size, or in its own made as small as the
 * phone is wide. A tap makes it fit and opens the [keyboard], and with that open it is a click for a program that takes the mouse.
 */
@Composable
fun Terminal(
	session: Session,
	frame: Frame?,
	pictures: Map<Int, Picture>,
	scrolled: Boolean,
	keyboard: Keyboard,
	onMeasured: (room: IntSize, cell: IntSize) -> Unit,
	onFit: () -> Unit,
	onScroll: (Int) -> Unit,
	onEnd: () -> Unit,
	modifier: Modifier,
) {
	val palette = paletteOf(session)
	val density = LocalDensity.current
	val ime = WindowInsets.ime
	val window = LocalWindowInfo.current.containerSize
	val insets = ScaffoldDefaults.contentWindowInsets
	val measurer = rememberTextMeasurer()
	val selection = rememberSelectionState()
	val selecting = selection.selectedTexts.isNotEmpty()
	var opened by remember { mutableStateOf<Pair<Int, Picture>?>(null) } // as it was, should its program delete it meanwhile

	val hundred = remember(measurer, density) {
		measurer.measure("0".repeat(100), TERMINAL_TEXT, softWrap = false).size.width // of a hundred columns
	}

	/** The height of a row, a pixel less than its text: Android leaves the last one without a background, which would show as a line. */
	fun rowOf(style: TextStyle) = measurer.measure("0", style).size.height - 1

	fun type() {
		onFit()
		keyboard.open()
	}

	LaunchedEffect(Unit) {
		snapshotFlow { selection.selectedTexts.isEmpty() }.drop(1).collect { ended ->
			if (ended && ime.getBottom(density) > 0) {
				keyboard.open() // the selection had taken the keyboard from it
			}
		}
	}

	BoxWithConstraints(
		modifier
			.fillMaxWidth()
			.background(palette.paper)
			.clipToBounds()
			.semantics {
				onClick("Type") {
					type()
					true
				}
			}
			.padding(horizontal = 4.dp),
	) {
		val width = constraints.maxWidth
		val height = constraints.maxHeight

		// The keyboard and the answers cover rows, but take none from the session: it would draw everything anew.
		val whole = with(density) { window.height - insets.getTop(this) - insets.getBottom(this) - (BAR_HEIGHT + KEYS_HEIGHT).roundToPx() }

		SideEffect {
			val room = IntSize(width * 100 / hundred, whole / rowOf(TERMINAL_TEXT))
			val cell = IntSize(hundred / 100, rowOf(TERMINAL_TEXT)) // in text of this size: a PC that shows the session too has its images by it

			onMeasured(room, cell)
		}

		AndroidView({ keyboard }, Modifier.size(1.dp))

		val then = remember(selecting) { frame }
		val shown = (if (selecting) then else frame) ?: return@BoxWithConstraints // a row that changes would clear the selection
		val scale = minOf(1f, width * 100f / (shown.size.width * hundred))
		val style = remember(scale, palette) { TERMINAL_TEXT.copy(color = palette.ink, fontSize = TERMINAL_TEXT.fontSize * scale) }
		val row = remember(measurer, style, density) { rowOf(style) }
		val cell = Size(hundred * scale / 100, row.toFloat())
		val drawn = drawnOf(shown, pictures, cell)
		val hidden = shown.lines.size * row - height // above the top, 0 and less when all of it is in sight
		val top = if (shown.cursor < 0) hidden else minOf(hidden, shown.cursor * row) // the cursor stays in sight over the keyboard

		fun open(image: Int) {
			opened = pictures[image]?.let { image to it }
		}

		SelectionContainer(
			state = selection,
			modifier = Modifier.tapping(selection) { at ->
				val x = (at.x / cell.width).toInt()
				val y = (at.y.toInt() + top).floorDiv(row) // less than 0 over its first row, where a short one leaves room
				val image = shown.strips.getOrNull(y)?.find { x in it }?.id?.takeIf { it in pictures }

				if (image != null && !(shown.mouse && session.shell)) { // a browser in a terminal is one image, whose clicks are its own
					open(image)
				} else if (ime.getBottom(density) == 0) {
					type() // ponytail: at each tap with a keyboard of keys or a floating one, whose program hears of no click then
				} else if (shown.mouse && y >= 0) {
					keyboard.press(Input.Mouse("click", button = 1, x, y))
					keyboard.press(Input.Mouse("release", button = 1, x, y))
				}
			},
		) {
			Column(
				Modifier
					.scrolling(if (shown.scrollsItself) row * WHEEL.toFloat() else row.toFloat(), onScroll)
					.fillMaxSize()
					.wrapContentHeight(Alignment.Top, unbounded = true)
					.offset { IntOffset(0, -top) },
			) {
				for ((y, line) in shown.lines.withIndex()) {
					val image = shown.strips[y].find { it.row == 0 && it.from == 0 }?.id // one that starts here

					key(shown.top + y) {
						TextRow(
							line = line,
							columns = shown.size.width,
							cursor = if (y == shown.cursor) shown.cursorX else -1,
							palette = palette,
							style = style,
							modifier = Modifier
								.height(with(density) { row.toDp() })
								.graphicsLayer() // or a row that changes has all of them drawn anew
								.drawing(shown.strips[y], drawn, cell)
								.then(if (image == null) Modifier else Modifier.asImage { open(image) }),
						)
					}
				}
			}
		}

		opened?.let { (id, picture) ->
			ImageViewer(pictures[id] ?: picture, onClose = { opened = null })
		}

		if (scrolled) {
			SmallFloatingActionButton(
				onClick = onEnd,
				modifier = Modifier
					.align(Alignment.BottomEnd)
					.padding(8.dp),
			) {
				Icon(painterResource(R.drawable.arrow_downward), "To the end")
			}
		}
	}
}

/** Has a screen reader say that an image is here, which is but spaces to it, and open that by [onOpen]. */
private fun Modifier.asImage(onOpen: () -> Unit): Modifier = semantics {
	contentDescription = "Image"

	onClick("Open") {
		onOpen()
		true
	}
}

/** Calls [onTap] with where a finger tapped, not when that cleared a [selection]. */
@Composable
private fun Modifier.tapping(selection: SelectionState, onTap: (Offset) -> Unit): Modifier {
	val tap by rememberUpdatedState(onTap)

	return pointerInput(selection) {
		var selecting = false

		detectTapGestures(
			onPress = { selecting = selection.selectedTexts.isNotEmpty() },
			onTap = {
				if (!selecting) {
					tap(it)
				}
			},
		)
	}
}

/** A row of a screen of [columns], its cursor in column [cursor], -1 for none. It is drawn anew when it changes. */
@Composable
private fun TextRow(
	line: String,
	columns: Int,
	cursor: Int,
	palette: Palette,
	style: TextStyle,
	modifier: Modifier,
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
		modifier = modifier.fillMaxWidth(),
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
