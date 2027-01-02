package pando.screens.terminal

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.exclude
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import pando.components.Choice
import pando.components.ConnectionLost
import pando.components.WhileShown
import pando.data.Session
import pando.data.SessionState

/** A session: its terminal as the daemon draws it, into which the phone's keyboard types, the keys that lacks, and a menu of what there is to [offer]. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TerminalScreen(
	session: Session,
	viewModel: TerminalViewModel,
	snackbar: SnackbarHostState,
	offer: () -> List<Choice>,
	onBack: () -> Unit,
) {
	val context = LocalContext.current
	val keyboard = remember { Keyboard(context, session.shell, viewModel::type) }

	WhileShown(viewModel) {
		viewModel.follow()
	}

	LaunchedEffect(viewModel.losses, session.state == SessionState.BLOCKED) {
		keyboard.forget() // what was typed got lost, or went to a question
	}

	LaunchedEffect(viewModel) {
		snapshotFlow { viewModel.frame to keyboard.follows }.collect { viewModel.field?.let(keyboard::follow) }
	}

	LaunchedEffect(viewModel) {
		snapshotFlow { viewModel.field == null }.collectLatest {
			delay(300) // a key that changes nothing there brings no new frame
			viewModel.field?.let(keyboard::follow)
		}
	}

	// On its side the keyboard leaves room for a few rows alone.
	val barless = WindowInsets.isImeVisible && LocalWindowInfo.current.containerDpSize.height < 480.dp

	Scaffold(
		topBar = {
			if (!barless) {
				TerminalTopBar(
					session = session,
					fits = viewModel.fits,
					onFit = { viewModel.fits = !viewModel.fits }, // a second tap can come before the first one is drawn
					offer = { listOf(Choice("Paste", run = keyboard::paste)) + offer() },
					onBack = onBack,
				)
			}
		},
		snackbarHost = { SnackbarHost(snackbar, Modifier.windowInsetsPadding(WindowInsets.ime.exclude(WindowInsets.navigationBars))) },
	) { room ->
		Column(
			Modifier
				.padding(room)
				.consumeWindowInsets(room)
				.imePadding(),
		) {
			viewModel.lost?.let { ConnectionLost(viewModel.host, it) }

			Terminal(
				session = session,
				frame = viewModel.frame,
				pictures = viewModel.pictures,
				scrolled = viewModel.scrolled,
				keyboard = keyboard,
				onMeasured = viewModel::measured,
				onFit = { viewModel.fits = true },
				onScroll = viewModel::scroll,
				onEnd = viewModel::live,
				modifier = Modifier.weight(1f),
			)

			if (session.state == SessionState.BLOCKED) {
				KeyBar {
					for ((label, answer) in ANSWERS) {
						KeyButton(label, onPress = { keyboard.press(answer) })
					}
				}
			}

			KeyBar {
				KeyButton("ctrl", "Control", held = keyboard.ctrl, onPress = keyboard::hold)

				for ((label, name, key) in KEYS) {
					KeyButton(label, name, goesOn = key.code in ARROWS, onPress = { keyboard.press(key) })
				}
			}
		}
	}
}
