package pando.components

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle

/** Runs [block] while the app is in front: it asks for nothing in a pocket. */
@Composable
fun WhileShown(key: Any?, block: suspend () -> Unit) {
	val owner = LocalLifecycleOwner.current

	LaunchedEffect(key) {
		owner.repeatOnLifecycle(Lifecycle.State.STARTED) { block() }
	}
}
