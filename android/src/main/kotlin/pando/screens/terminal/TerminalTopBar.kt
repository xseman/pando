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
import kotlinx.coroutines.flow.filter
import pando.R
import pando.components.Choice
import pando.data.Session

val BAR_HEIGHT = 64.dp

/** What [session] it is, whether it [fits] the phone, and the menu of what there is to do with it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TerminalTopBar(
	session: Session,
	fits: Boolean,
	onFit: () -> Unit,
	offer: () -> List<Choice>,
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
				checked = fits,
				onCheckedChange = { onFit() },
				colors = IconButtonDefaults.iconToggleButtonColors(
					checkedContainerColor = colors.secondaryContainer,
					checkedContentColor = colors.onSecondaryContainer,
				),
			) {
				Icon(painterResource(R.drawable.smartphone), "Fit to this phone")
			}

			MoreMenu(offer)
		},
	)
}

/** A menu that leaves the keyboard to the window under it, which would else lay itself out as if that closed. */
private val OVER_KEYBOARD = PopupProperties(FLAG_WATCH_OUTSIDE_TOUCH or FLAG_LAYOUT_IN_SCREEN or FLAG_ALT_FOCUSABLE_IM)

/** The menu behind three dots, with what it is to [offer] by the time it opens. */
@Composable
private fun MoreMenu(offer: () -> List<Choice>) {
	var opened by remember { mutableStateOf(false) }

	IconButton(onClick = { opened = true }) {
		Icon(painterResource(R.drawable.more_vert), "More")
	}

	DropdownMenu(expanded = opened, onDismissRequest = { opened = false }, properties = OVER_KEYBOARD) {
		for (choice in offer()) {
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
