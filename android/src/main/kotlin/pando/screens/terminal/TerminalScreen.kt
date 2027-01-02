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
import pando.components.ConnectionLost
import pando.components.WhileShown
import pando.data.MachineRepository
import pando.data.Session
import pando.data.SessionState
import pando.screens.sessions.Actions

/** A session: its terminal as the daemon draws it, into which the phone's keyboard types, and the keys that lacks. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TerminalScreen(session: Session, repository: MachineRepository, actions: Actions, snackbar: SnackbarHostState, onBack: () -> Unit) {
	val context = LocalContext.current
	val view = remember { SessionView(session.id, repository) }
	val keyboard = remember { Keyboard(context, session.shell) { view.type(it) } }

	WhileShown(view) {
		view.follow()
	}

	LaunchedEffect(view.losses, session.state == SessionState.BLOCKED) {
		keyboard.forget() // what was typed got lost, or went to a question
	}

	LaunchedEffect(view) {
		snapshotFlow { view.frame to keyboard.follows }.collect { view.field?.let(keyboard::follow) }
	}

	LaunchedEffect(view) {
		snapshotFlow { view.field == null }.collectLatest {
			delay(300) // a key that changes nothing there brings no new frame
			view.field?.let(keyboard::follow)
		}
	}

	// On its side the keyboard leaves room for a few rows alone.
	val barless = WindowInsets.isImeVisible && LocalWindowInfo.current.containerDpSize.height < 480.dp

	Scaffold(
		topBar = {
			if (!barless) {
				TerminalTopBar(session, view, keyboard, actions, onBack)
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
			repository.lost?.let { ConnectionLost(repository.host, it) }

			Terminal(session, view, keyboard, Modifier.weight(1f))

			if (session.state == SessionState.BLOCKED) {
				KeyBar {
					for ((label, answer) in ANSWERS) {
						KeyButton(label, onPress = { keyboard.press(answer) })
					}
				}
			}

			KeyBar {
				KeyButton("ctrl", held = keyboard.ctrl, onPress = keyboard::hold)

				for ((label, key) in KEYS) {
					KeyButton(label, goesOn = key.code in ARROWS, onPress = { keyboard.press(key) })
				}
			}
		}
	}
}
