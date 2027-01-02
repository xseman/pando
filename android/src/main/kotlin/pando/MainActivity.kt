package pando

import android.content.SharedPreferences
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.contentcapture.ContentCaptureManager
import androidx.core.content.edit
import kotlinx.coroutines.launch
import pando.components.Choice
import pando.components.Menu
import pando.components.MenuSheet
import pando.components.Question
import pando.components.QuestionDialog
import pando.components.WhileShown
import pando.data.Remote
import pando.data.findMachines
import pando.screens.sessions.Actions
import pando.screens.sessions.SessionsScreen
import pando.screens.terminal.TerminalScreen
import pando.theme.PandoTheme

class MainActivity : ComponentActivity() {
	@OptIn(ExperimentalComposeUiApi::class)
	override fun onCreate(savedInstanceState: Bundle?) {
		super.onCreate(savedInstanceState)
		enableEdgeToEdge()
		ContentCaptureManager.isEnabled = false // or the system gets to read what the sessions show, all of it at each change

		setContent {
			PandoTheme {
				App(getPreferences(MODE_PRIVATE))
			}
		}
	}
}

/** The sessions of the machine the user named, and over them the one they opened and what the app asks. */
@Composable
private fun App(settings: SharedPreferences) {
	var host by rememberSaveable { mutableStateOf(settings.getString("host", "").orEmpty()) }
	var opened by rememberSaveable { mutableStateOf<String?>(null) }

	val remote = remember(host) { Remote(host) }
	val actions = remember(remote) { Actions(remote, onOpen = { opened = it }) }
	val place = key(host) { rememberLazyListState() } // the list of another machine starts at its top
	val scope = rememberCoroutineScope()

	/** The rows folded the other way than at the daemon, whose folds are those of its TUIs. */
	var toggled by remember { mutableStateOf(settings.getStringSet("toggled", null).orEmpty()) }

	fun connect(name: String) {
		settings.edit { putString("host", name) }
		host = name
	}

	fun nameMachine() {
		actions.question = Question("Machine", "Its name in Tailscale.", field = host, yes = "Connect", onYes = ::connect)
	}

	/** The machines that let the phone in before: they are found though the one it is connected to is off. */
	fun known(): Set<String> = settings.getStringSet("machines", null).orEmpty() + host

	fun pickMachine() {
		val choices = mutableStateListOf(Choice("Another…", run = ::nameMachine))

		actions.menu = Menu("Machines that let this phone in", choices)

		scope.launch {
			findMachines(known(), remote).collect { name ->
				choices.add(0, Choice(name, note = if (name == host) "connected" else "") { connect(name) }) // what is there stays in place
				settings.edit { putStringSet("machines", known() + name) }
			}
		}
	}

	if (host.isNotEmpty()) {
		WhileShown(remote) {
			remote.follow()
		}
	}

	val session = remote.machine?.sessions?.find { it.id == opened }

	LaunchedEffect(remote, session?.id) {
		remote.watch(session?.id)
	}

	LaunchedEffect(Unit) {
		if (host.isEmpty()) {
			nameMachine()
		}
	}

	if (session != null) {
		BackHandler { opened = null }

		key(session.id) {
			TerminalScreen(session, remote, actions, onBack = { opened = null })
		}
	} else {
		SessionsScreen(
			remote = remote,
			actions = actions,
			place = place,
			toggled = toggled,
			onToggle = {
				toggled = if (it in toggled) toggled - it else toggled + it
				settings.edit { putStringSet("toggled", toggled) }
			},
			onOpen = { opened = it },
			onMachine = { if (host.isEmpty()) nameMachine() else pickMachine() },
		)
	}

	Asked(actions)
}

/** What [actions] ask, over all else. */
@Composable
private fun Asked(actions: Actions) {
	actions.menu?.let { menu ->
		MenuSheet(menu, onDismiss = { actions.menu = null })
	}

	actions.question?.let { question ->
		key(question) {
			QuestionDialog(question, onDismiss = { actions.question = null })
		}
	}
}
