package pando.components

import android.view.WindowManager.LayoutParams.SOFT_INPUT_STATE_UNCHANGED
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.window.DialogWindowProvider

/** What to answer with [yes], and with a text where there is a [field], which starts as that. */
class Question(
	val title: String,
	val text: String = "",
	val field: String? = null,
	val yes: String,
	val onYes: (String) -> Unit,
)

/** Asks [question] over all else. */
@Composable
fun QuestionDialog(question: Question, onDismiss: () -> Unit) {
	val start = question.field.orEmpty()
	val answer = rememberTextFieldState(start, TextRange(0, start.length))
	val focus = remember { FocusRequester() }

	fun yes() {
		onDismiss()
		question.onYes(answer.text.toString().trim())
	}

	AlertDialog(
		onDismissRequest = onDismiss,
		title = { Text(question.title) },
		text = {
			if (question.field == null) {
				Text(question.text, Modifier.verticalScroll(rememberScrollState()))
			} else {
				OutlinedTextField(
					state = answer,
					supportingText = { Text(question.text) },
					lineLimits = TextFieldLineLimits.SingleLine,
					keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done), // names: nothing to correct
					onKeyboardAction = { yes() },
					modifier = Modifier.focusRequester(focus),
				)

				val window = (LocalView.current.parent as DialogWindowProvider).window

				LaunchedEffect(Unit) {
					window.setSoftInputMode(SOFT_INPUT_STATE_UNCHANGED) // or Android may close the keyboard once the field has opened it
					focus.requestFocus()
				}
			}
		},
		dismissButton = {
			TextButton(onClick = onDismiss) {
				Text("Cancel")
			}
		},
		confirmButton = {
			TextButton(onClick = ::yes) {
				Text(question.yes)
			}
		},
	)
}
