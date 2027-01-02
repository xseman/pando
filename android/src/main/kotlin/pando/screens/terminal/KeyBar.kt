package pando.screens.terminal

import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import pando.data.CTRL
import pando.data.DOWN
import pando.data.ENTER
import pando.data.ESC
import pando.data.Input
import pando.data.LEFT
import pando.data.RIGHT
import pando.data.SHIFT
import pando.data.TAB
import pando.data.UP
import pando.theme.TERMINAL_TEXT

val KEYS_HEIGHT = 56.dp

/**
 * The keys a phone's keyboard lacks, and those an agent is answered with while it is closed, each with its name for a screen reader. ^C
 * is far from the arrows, where a finger that slips would interrupt the agent.
 */
val KEYS = listOf(
	Triple("^C", "Control C", Input.Key('c'.code, CTRL)),
	Triple("esc", "Escape", Input.Key(ESC)),
	Triple("tab", "Tab", Input.Key(TAB)),
	Triple("⇧tab", "Shift tab", Input.Key(TAB, SHIFT)),
	Triple("←", "Left", Input.Key(LEFT)),
	Triple("↓", "Down", Input.Key(DOWN)),
	Triple("↑", "Up", Input.Key(UP)),
	Triple("→", "Right", Input.Key(RIGHT)),
	Triple("⏎", "Enter", Input.Key(ENTER)),
)

/** The keys that go on while they are held. */
val ARROWS = setOf(LEFT, DOWN, UP, RIGHT)

/** The answers of a question an agent asks. */
val ANSWERS = listOf("1", "2", "3", "4", "5").map { it to Input.Text(it) }

/** A row of [keys] as wide as each other. */
@Composable
fun KeyBar(keys: @Composable RowScope.() -> Unit) {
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
fun RowScope.KeyButton(
	label: String,
	name: String = label,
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
		modifier = Modifier
			.weight(1f)
			.semantics { contentDescription = name },
	) {
		Text(
			text = label,
			fontFamily = TERMINAL_TEXT.fontFamily,
			maxLines = 1,
			softWrap = false,
			autoSize = TextAutoSize.StepBased(minFontSize = 6.sp, maxFontSize = MaterialTheme.typography.labelLarge.fontSize),
		)
	}
}
