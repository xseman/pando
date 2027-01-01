package pando

import android.view.WindowManager.LayoutParams.FLAG_ALT_FOCUSABLE_IM
import android.view.WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN
import android.view.WindowManager.LayoutParams.FLAG_WATCH_OUTSIDE_TOUCH
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.rememberScrollableState
import androidx.compose.foundation.gestures.scrollable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.exclude
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.text.selection.SelectionState
import androidx.compose.foundation.text.selection.rememberSelectionState
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.ScaffoldDefaults
import androidx.compose.material3.SmallFloatingActionButton
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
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
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.PopupProperties
import androidx.core.graphics.toColorInt
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlin.math.roundToInt

/**
 * The text of a session that takes the phone's size, and the largest in one that
 * keeps its own. The font is Adwaita Mono, as Android's own has none of the
 * lines and marks agents draw, and what fills in for them is of other widths.
 */
val TEXT = TextStyle(
	fontFamily = FontFamily(Font(R.font.mono)),
	fontSize = 12.sp,
	lineHeight = 1.25.em,
	lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Center, LineHeightStyle.Trim.None),
)

private val BAR_HEIGHT = 64.dp
private val KEYS_HEIGHT = 56.dp

/** The keys a phone's keyboard lacks, and those an agent is answered with while it is closed. */
private val KEYS = listOf(
	"esc" to Input.Key(ESC),
	"tab" to Input.Key(TAB),
	"⇧tab" to Input.Key(TAB, SHIFT),
	"^C" to Input.Key('c'.code, CTRL),
	"←" to Input.Key(LEFT),
	"↓" to Input.Key(DOWN),
	"↑" to Input.Key(UP),
	"→" to Input.Key(RIGHT),
	"⏎" to Input.Key(ENTER),
)

/** The keys that go on while they are held. */
private val ARROWS = setOf(LEFT, DOWN, UP, RIGHT)

/** The answers of a question an agent asks. */
private val ANSWERS = listOf("1", "2", "3", "4", "5").map { it to Input.Text(it) }

/** A session: its screen as the daemon draws it, into which the phone's keyboard types, and the keys that lacks. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SessionScreen(session: Session, remote: Remote, actions: Actions, onBack: () -> Unit) {
	val context = LocalContext.current
	val view = remember { SessionView(session.id, remote) }
	val typist = remember { Typist(context, session.shell) { view.type(it) } }

	WhileShown(view) {
		view.follow()
	}

	LaunchedEffect(view.losses, session.state == State.BLOCKED) {
		typist.forget() // what was typed got lost, or went to a question
	}

	LaunchedEffect(view) {
		snapshotFlow { view.screen to typist.follows }.collect { view.field?.let(typist::follow) }
	}

	LaunchedEffect(view) {
		snapshotFlow { view.field == null }.collectLatest {
			delay(300) // a key that changes nothing there brings no new screen
			view.field?.let(typist::follow)
		}
	}

	// On its side the keyboard leaves room for a few rows alone.
	val barless = WindowInsets.isImeVisible && LocalWindowInfo.current.containerDpSize.height < 480.dp

	Scaffold(
		topBar = {
			if (!barless) {
				Bar(session, view, typist, actions, onBack)
			}
		},
		snackbarHost = { SnackbarHost(remote.messages, Modifier.windowInsetsPadding(WindowInsets.ime.exclude(WindowInsets.navigationBars))) },
	) { room ->
		Column(
			Modifier
				.padding(room)
				.consumeWindowInsets(room)
				.imePadding(),
		) {
			if (remote.lost != null) {
				Lost(remote)
			}

			Terminal(session, view, typist, Modifier.weight(1f))

			if (session.state == State.BLOCKED) {
				Keys {
					for ((label, answer) in ANSWERS) {
						Key(label, onPress = { typist.press(answer) })
					}
				}
			}

			Keys {
				Key("ctrl", held = typist.ctrl, onPress = typist::hold)

				for ((label, key) in KEYS) {
					Key(label, goesOn = key.code in ARROWS, onPress = { typist.press(key) })
				}
			}
		}
	}
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Bar(
	session: Session,
	view: SessionView,
	typist: Typist,
	actions: Actions,
	onBack: () -> Unit,
) {
	val place = listOf(session.state.label, session.workspace.projectName, session.workspace.branch, session.host)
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
			IconButton(onClick = onBack) {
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

			More(session, typist, actions)
		},
	)
}

/** A menu that leaves the keyboard to the window under it, which would else lay itself out as if that closed. */
private val OVER_KEYBOARD = PopupProperties(FLAG_WATCH_OUTSIDE_TOUCH or FLAG_LAYOUT_IN_SCREEN or FLAG_ALT_FOCUSABLE_IM)

/** What can be done with a session besides typing into it. */
@Composable
private fun More(session: Session, typist: Typist, actions: Actions) {
	var opened by remember { mutableStateOf(false) }

	IconButton(onClick = { opened = true }) {
		Icon(painterResource(R.drawable.more_vert), "More")
	}

	DropdownMenu(expanded = opened, onDismissRequest = { opened = false }, properties = OVER_KEYBOARD) {
		for (choice in listOf(Choice("Paste") { typist.paste() }) + actions.of(session)) {
			DropdownMenuItem(
				text = { Text(choice.label) },
				onClick = {
					opened = false
					choice.run()
				},
			)
		}
	}
}

/**
 * The session's screen, its last row at the bottom: in the phone's size, or in its own made as small as the phone is wide. A tap
 * makes it fit and opens the keyboard, and with that open it is a click for a program that takes the mouse.
 */
@Composable
private fun Terminal(session: Session, view: SessionView, typist: Typist, modifier: Modifier) {
	val palette = paletteOf(session)
	val density = LocalDensity.current
	val keyboard = WindowInsets.ime
	val window = LocalWindowInfo.current.containerSize
	val insets = ScaffoldDefaults.contentWindowInsets
	val measurer = rememberTextMeasurer()
	val selection = rememberSelectionState()
	val selecting = selection.selectedTexts.isNotEmpty()
	var opened by remember { mutableStateOf<Pair<Int, Picture>?>(null) } // as it was, should its program delete it meanwhile

	val hundred = remember(measurer, density) {
		measurer.measure("0".repeat(100), TEXT, softWrap = false).size.width // of a hundred columns
	}

	/** The height of a row, a pixel less than its text: Android leaves the last one without a background, which would show as a line. */
	fun rowOf(style: TextStyle) = measurer.measure("0", style).size.height - 1

	fun type() {
		view.fits = true
		typist.open()
	}

	LaunchedEffect(selecting) {
		if (!selecting && keyboard.getBottom(density) > 0) {
			typist.open() // the selection had taken the keyboard from it
		}
	}

	BoxWithConstraints(
		modifier
			.fillMaxWidth()
			.background(palette.paper)
			.clipToBounds()
			.semantics { onClick("Type") { type(); true } }
			.padding(horizontal = 4.dp),
	) {
		val width = constraints.maxWidth
		val height = constraints.maxHeight

		// The keyboard and the answers cover rows, but take none from the session: it would draw everything anew.
		val whole = with(density) { window.height - insets.getTop(this) - insets.getBottom(this) - (BAR_HEIGHT + KEYS_HEIGHT).roundToPx() }

		SideEffect {
			view.room = IntSize(width * 100 / hundred, whole / rowOf(TEXT))
			view.cell = IntSize(hundred / 100, rowOf(TEXT)) // in text of this size: a PC that shows the session too has its images by it
		}

		AndroidView({ typist }, Modifier.size(1.dp))

		val screen = held(view.screen, selecting) ?: return@BoxWithConstraints
		val scale = minOf(1f, width * 100f / (screen.size.width * hundred))
		val style = remember(scale, palette) { TEXT.copy(color = palette.ink, fontSize = TEXT.fontSize * scale) }
		val row = remember(measurer, style, density) { rowOf(style) }
		val cell = Size(hundred * scale / 100, row.toFloat())
		val drawn = drawnOf(screen, view.pictures, cell)
		val hidden = screen.lines.size * row - height // above the top, 0 and less when all of it is in sight
		val top = if (screen.cursor < 0) hidden else minOf(hidden, screen.cursor * row) // the cursor stays in sight over the keyboard

		fun open(image: Int) {
			opened = view.pictures[image]?.let { image to it }
		}

		SelectionContainer(
			state = selection,
			modifier = Modifier.tapping(selection) { at ->
				val x = (at.x / cell.width).toInt()
				val y = (at.y.toInt() + top).floorDiv(row) // less than 0 over its first row, where a short one leaves room
				val image = screen.strips.getOrNull(y)?.find { x in it }?.id?.takeIf { it in view.pictures }

				if (image != null && !(screen.mouse && session.shell)) { // a browser in a terminal is one image, whose clicks are its own
					open(image)
				} else if (keyboard.getBottom(density) == 0) {
					type() // ponytail: at each tap with a keyboard of keys or a floating one, whose program hears of no click then
				} else if (screen.mouse && y >= 0) {
					typist.press(Input.Mouse("click", button = 1, x, y))
					typist.press(Input.Mouse("release", button = 1, x, y))
				}
			},
		) {
			Column(
				Modifier
					.scrolling(if (screen.scrollsItself) row * WHEEL.toFloat() else row.toFloat(), view::scroll)
					.fillMaxSize()
					.wrapContentHeight(Alignment.Top, unbounded = true)
					.offset { IntOffset(0, -top) },
			) {
				for ((y, line) in screen.lines.withIndex()) {
					val image = screen.strips[y].find { it.row == 0 && it.from == 0 }?.id // one that starts here

					key(screen.top + y) {
						TextRow(
							line = line,
							columns = screen.size.width,
							cursor = if (y == screen.cursor) screen.cursorX else -1,
							palette = palette,
							style = style,
							modifier = Modifier
								.height(with(density) { row.toDp() })
								.graphicsLayer() // or a row that changes has all of them drawn anew
								.drawing(screen.strips[y], drawn, cell)
								.then(if (image == null) Modifier else Modifier.asImage { open(image) }),
						)
					}
				}
			}
		}

		opened?.let { (id, picture) ->
			Viewer(view.pictures[id] ?: picture, onClose = { opened = null })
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

/** The [screen], as it was when a part of it was selected: a row that changes clears the selection. */
@Composable
private fun held(screen: Screen?, selecting: Boolean): Screen? {
	val then = remember(selecting) { screen }

	return if (selecting) then else screen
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

/** A row of [keys] as wide as each other. */
@Composable
private fun Keys(keys: @Composable RowScope.() -> Unit) {
	Row(
		modifier = Modifier
			.height(KEYS_HEIGHT)
			.padding(horizontal = 8.dp),
		horizontalArrangement = Arrangement.spacedBy(4.dp),
		verticalAlignment = Alignment.CenterVertically,
		content = keys,
	)
}

/** A key, [held] down for the next one, or pressed again and again while it is if it [goesOn]. */
@Composable
private fun RowScope.Key(
	label: String,
	held: Boolean = false,
	goesOn: Boolean = false,
	onPress: () -> Unit,
) {
	val colors = if (held) ButtonDefaults.buttonColors() else ButtonDefaults.filledTonalButtonColors()
	val touch = remember { MutableInteractionSource() }
	val pressed by touch.collectIsPressedAsState()
	var repeated by remember { mutableStateOf(false) }

	if (goesOn) {
		LaunchedEffect(pressed) {
			repeated = false // after the click that ends a hold too: that of a screen reader comes without a press

			if (pressed) {
				delay(400)
				repeated = true

				while (true) {
					onPress()
					delay(50)
				}
			}
		}
	}

	Button(
		onClick = {
			if (!repeated) {
				onPress()
			}
		},
		colors = colors,
		contentPadding = PaddingValues(0.dp),
		interactionSource = touch,
		shape = MaterialTheme.shapes.small,
		modifier = Modifier.weight(1f),
	) {
		Text(
			text = label,
			fontFamily = TEXT.fontFamily,
			maxLines = 1,
			softWrap = false,
			autoSize = TextAutoSize.StepBased(minFontSize = 6.sp, maxFontSize = MaterialTheme.typography.labelLarge.fontSize),
		)
	}
}
