package pando.screens.terminal

import android.view.WindowManager.LayoutParams.FLAG_ALT_FOCUSABLE_IM
import android.view.WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN
import android.view.WindowManager.LayoutParams.FLAG_WATCH_OUTSIDE_TOUCH
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.PopupProperties
import pando.R
import pando.components.Choice
import pando.data.Session
import pando.screens.sessions.Actions

val BAR_HEIGHT = 64.dp

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TerminalTopBar(
	session: Session,
	view: SessionView,
	keyboard: Keyboard,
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

			MoreMenu(session, keyboard, actions)
		},
	)
}

/** A menu that leaves the keyboard to the window under it, which would else lay itself out as if that closed. */
private val OVER_KEYBOARD = PopupProperties(FLAG_WATCH_OUTSIDE_TOUCH or FLAG_LAYOUT_IN_SCREEN or FLAG_ALT_FOCUSABLE_IM)

/** What can be done with a session besides typing into it. */
@Composable
private fun MoreMenu(session: Session, keyboard: Keyboard, actions: Actions) {
	var opened by remember { mutableStateOf(false) }

	IconButton(onClick = { opened = true }) {
		Icon(painterResource(R.drawable.more_vert), "More")
	}

	DropdownMenu(expanded = opened, onDismissRequest = { opened = false }, properties = OVER_KEYBOARD) {
		for (choice in listOf(Choice("Paste") { keyboard.paste() }) + actions.of(session)) {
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
