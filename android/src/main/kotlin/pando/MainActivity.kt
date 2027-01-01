package pando

import android.content.SharedPreferences
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.contentcapture.ContentCaptureManager
import androidx.core.content.edit
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle

class MainActivity : ComponentActivity() {
	@OptIn(ExperimentalComposeUiApi::class)
	override fun onCreate(savedInstanceState: Bundle?) {
		super.onCreate(savedInstanceState)
		enableEdgeToEdge()
		ContentCaptureManager.isEnabled = false // or the system gets to read what the sessions show, all of it at each change

		setContent {
			val colors = if (isSystemInDarkTheme()) dynamicDarkColorScheme(this) else dynamicLightColorScheme(this)

			MaterialTheme(colorScheme = colors) {
				App(getPreferences(MODE_PRIVATE))
			}
		}
	}
}

/** The sessions of the machine the user named, and over them the one they opened. */
@Composable
private fun App(settings: SharedPreferences) {
	var host by rememberSaveable { mutableStateOf(settings.getString("host", "").orEmpty()) }
	var opened by rememberSaveable { mutableStateOf<String?>(null) }

	val remote = remember(host) { Remote(host) }
	val place = key(host) { rememberLazyListState() } // the list of another machine starts at its top

	/** The rows folded the other way than at the daemon, whose folds are those of its TUIs. */
	var toggled by remember { mutableStateOf(settings.getStringSet("toggled", null).orEmpty()) }

	if (host.isNotEmpty()) {
		WhileShown(remote) {
			remote.follow()
		}
	}

	val session = remote.sessions?.find { it.id == opened }

	LaunchedEffect(remote, session?.id) {
		remote.watch(session?.id)
	}

	if (session != null) {
		BackHandler { opened = null }

		key(session.id) {
			SessionScreen(session, remote, onOpen = { opened = it })
		}
	} else {
		SessionList(
			remote = remote,
			place = place,
			toggled = toggled,
			onToggle = {
				toggled = if (it in toggled) toggled - it else toggled + it
				settings.edit { putStringSet("toggled", toggled) }
			},
			onOpen = { opened = it },
			onHost = {
				settings.edit { putString("host", it) }
				host = it
			},
		)
	}
}

/** Runs [block] while the app is in front: it asks for nothing in a pocket. */
@Composable
fun WhileShown(key: Any?, block: suspend () -> Unit) {
	val owner = LocalLifecycleOwner.current

	LaunchedEffect(key) {
		owner.repeatOnLifecycle(Lifecycle.State.STARTED) { block() }
	}
}
