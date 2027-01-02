package pando

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.contentcapture.ContentCaptureManager
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.rememberViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import kotlinx.coroutines.flow.collectLatest
import pando.components.MenuSheet
import pando.components.QuestionDialog
import pando.components.WhileShown
import pando.data.Settings
import pando.screens.sessions.Actions
import pando.screens.sessions.SessionsScreen
import pando.screens.sessions.SessionsViewModel
import pando.screens.terminal.TerminalScreen
import pando.screens.terminal.TerminalViewModel
import pando.theme.PandoTheme

class MainActivity : ComponentActivity() {
	@OptIn(ExperimentalComposeUiApi::class)
	override fun onCreate(savedInstanceState: Bundle?) {
		super.onCreate(savedInstanceState)
		enableEdgeToEdge()
		ContentCaptureManager.isEnabled = false // or the system gets to read what the sessions show, all of it at each change

		val settings = Settings(getPreferences(MODE_PRIVATE))

		setContent {
			PandoTheme {
				App(settings)
			}
		}
	}
}

/** The sessions of the machine the user named, and over them the one they opened and what the app asks. */
@Composable
private fun App(settings: Settings) {
	val sessions = viewModel { SessionsViewModel(settings, createSavedStateHandle()) }
	val repository = sessions.repository
	val opened = sessions.opened
	val place = key(sessions.host) { rememberLazyListState() } // the list of another machine starts at its top
	val snackbar = remember { SnackbarHostState() }

	WhileShown(repository) {
		sessions.follow()
	}

	LaunchedEffect(repository) {
		repository.messages.collectLatest(snackbar::showSnackbar)
	}

	if (opened != null) {
		BackHandler(onBack = sessions::close)

		key(opened.id) {
			val terminal = viewModel(rememberViewModelStoreOwner()) { TerminalViewModel(opened.id, repository) }

			TerminalScreen(opened, terminal, snackbar, offer = { sessions.actions.of(opened) }, onBack = sessions::close)
		}
	} else {
		SessionsScreen(sessions, place, snackbar)
	}

	Asked(sessions.actions)
}

/** What [actions] ask, over all else. */
@Composable
private fun Asked(actions: Actions) {
	actions.menu?.let { menu ->
		MenuSheet(menu, onMore = { actions.menu = it }, onDismiss = { actions.menu = null })
	}

	actions.question?.let { question ->
		key(question) {
			QuestionDialog(question, onDismiss = { actions.question = null })
		}
	}
}
