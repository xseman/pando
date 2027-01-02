package pando.screens.terminal

import android.content.ClipboardManager
import android.content.Context
import android.text.Editable
import android.text.InputType
import android.text.Selection
import android.view.KeyCharacterMap
import android.view.KeyEvent
import android.view.View
import android.view.inputmethod.BaseInputConnection
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputMethodManager
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import pando.data.ALT
import pando.data.CTRL
import pando.data.DELETE
import pando.data.DOWN
import pando.data.END
import pando.data.ENTER
import pando.data.ESC
import pando.data.Field
import pando.data.HOME
import pando.data.Input
import pando.data.LEFT
import pando.data.PAGE_DOWN
import pando.data.PAGE_UP
import pando.data.RIGHT
import pando.data.SHIFT
import pando.data.TAB
import pando.data.UP
import pando.data.backspace
import pando.data.charactersOf
import pando.data.edit
import pando.data.withCtrl

/** Words to an agent: corrected, predicted, dictated. */
private const val WORDS = InputType.TYPE_CLASS_TEXT or
	InputType.TYPE_TEXT_FLAG_MULTI_LINE or
	InputType.TYPE_TEXT_FLAG_AUTO_CORRECT or
	InputType.TYPE_TEXT_FLAG_CAP_SENTENCES

/** Commands to a shell: typed as they are. */
private const val COMMANDS = InputType.TYPE_CLASS_TEXT or
	InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS or
	InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD

/** Stands for what the session has until it shows that: a word typed there is a new one, and starts no sentence. */
private val SOMETHING = Field(", ", 2)
private val NOTHING = Field("", 0)

/** The keys of a keyboard that have no text. */
private val NUMBERS = mapOf(
	KeyEvent.KEYCODE_ENTER to ENTER,
	KeyEvent.KEYCODE_NUMPAD_ENTER to ENTER,
	KeyEvent.KEYCODE_TAB to TAB,
	KeyEvent.KEYCODE_ESCAPE to ESC,
	KeyEvent.KEYCODE_DPAD_UP to UP,
	KeyEvent.KEYCODE_DPAD_DOWN to DOWN,
	KeyEvent.KEYCODE_DPAD_LEFT to LEFT,
	KeyEvent.KEYCODE_DPAD_RIGHT to RIGHT,
	KeyEvent.KEYCODE_FORWARD_DEL to DELETE,
	KeyEvent.KEYCODE_PAGE_UP to PAGE_UP,
	KeyEvent.KEYCODE_PAGE_DOWN to PAGE_DOWN,
	KeyEvent.KEYCODE_MOVE_HOME to HOME,
	KeyEvent.KEYCODE_MOVE_END to END,
)

/**
 * Where the phone's keyboard types, which it takes for a field with the [line] the session has at its cursor. It can so correct a word,
 * predict the next and move among them, and [onInput] hears the keys that make the same of the session's line.
 */
class Keyboard(
	context: Context,
	private val shell: Boolean,
	private val onInput: (Input) -> Unit,
) : View(context) {
	/** Whether ctrl is held for the next key. */
	var ctrl by mutableStateOf(false)
		private set

	private val ime = context.getSystemService(InputMethodManager::class.java)
	private val clipboard = context.getSystemService(ClipboardManager::class.java)
	private val line = Editable.Factory.getInstance().newEditable("").also { Selection.setSelection(it, 0) }

	/** The line as the session has it. */
	private var sent = NOTHING

	/** Whether the keyboard has changed nothing in the line so far. */
	private var fresh by mutableStateOf(true)

	/** The accent a keyboard with keys was given for the letter that comes next. */
	private var accent = 0

	init {
		isFocusable = true
		isFocusableInTouchMode = true
		defaultFocusHighlightEnabled = false
	}

	/** Opens the keyboard. */
	fun open() {
		requestFocus()
		ime.showSoftInput(this, 0)
	}

	/** Holds ctrl for the next key, or lets go of it. */
	fun hold() {
		ctrl = !ctrl
		begin(SOMETHING)
		restart() // or that key comes as the end of the word before it
	}

	/** Gives the session what is no part of the line, and may make it another than the one typed here. */
	fun press(input: Input) {
		sync() // what the keyboard changed just before it, in the same batch

		val held = ctrl && input is Input.Key

		onInput(if (held) input.withCtrl() else input)

		ctrl = false
		begin(if (input == Input.Key(ENTER)) NOTHING else SOMETHING)

		if (held) {
			restart()
		} else {
			tell()
		}
	}

	/** Whether the keyboard goes on from what the session shows, until it changes that. */
	val follows get() = fresh && !ctrl

	/** Gives the keyboard the [field] the session shows. */
	fun follow(field: Field) {
		if (follows && field != sent) {
			begin(field)
			tell()
		}
	}

	/** Takes what comes next for a word of its own, whatever the session has before it. */
	fun forget() {
		begin(SOMETHING)
		tell()
	}

	/** Has the keyboard begin anew, which loses a letter typed just then. */
	private fun restart() {
		if (shell) {
			tell() // no word is composed there
		} else {
			ime.restartInput(this)
		}
	}

	/** Gives the session what was copied on the phone. */
	fun paste() {
		val copied = clipboard.primaryClip?.getItemAt(0)?.coerceToText(context)

		if (!copied.isNullOrEmpty()) {
			press(Input.Paste(copied.toString()))
		}
	}

	private fun begin(field: Field) {
		line.clear()
		line.append(field.text)
		Selection.setSelection(line, field.at)

		sent = field
		fresh = true
	}

	/** Makes of the session's line what the keyboard made of [line]. */
	private fun sync() {
		val now = Field(line.toString(), Selection.getSelectionEnd(line))
		val inputs = edit(sent, now)

		for (input in inputs) {
			onInput(input)
		}

		fresh = fresh && inputs.isEmpty()
		sent = now
		tell()
	}

	/** Tells the keyboard where the cursor is, by which it knows that the line changed. */
	private fun tell() {
		ime.updateSelection(
			this,
			Selection.getSelectionStart(line),
			Selection.getSelectionEnd(line),
			BaseInputConnection.getComposingSpanStart(line),
			BaseInputConnection.getComposingSpanEnd(line),
		)
	}

	override fun onCheckIsTextEditor() = true

	/** The session is left: nothing is there to type into. */
	override fun onDetachedFromWindow() {
		ime.hideSoftInputFromWindow(windowToken, 0)
		super.onDetachedFromWindow()
	}

	override fun onCreateInputConnection(info: EditorInfo): InputConnection {
		val connection = Connection()

		BaseInputConnection.removeComposingSpans(line)
		fresh = true // the session may have changed while the keyboard was closed

		info.inputType = if (shell) COMMANDS else WORDS
		info.imeOptions = EditorInfo.IME_ACTION_NONE or EditorInfo.IME_FLAG_NO_FULLSCREEN or EditorInfo.IME_FLAG_NO_EXTRACT_UI
		info.initialSelStart = sent.at
		info.initialSelEnd = sent.at
		info.setInitialSurroundingText(line)
		info.initialCapsMode = connection.getCursorCapsMode(info.inputType)

		return connection
	}

	/** A key of a keyboard with keys, or one the phone's sends as such. */
	override fun onKeyDown(code: Int, event: KeyEvent): Boolean {
		val mod = (if (event.isShiftPressed) SHIFT else 0) or (if (event.isAltPressed) ALT else 0) or (if (event.isCtrlPressed) CTRL else 0)
		val number = NUMBERS[code]
		val letter = event.unicodeChar

		when {
			number != null -> press(Input.Key(number, mod))
			code == KeyEvent.KEYCODE_DEL -> delete()
			letter and KeyCharacterMap.COMBINING_ACCENT != 0 -> accent = letter and KeyCharacterMap.COMBINING_ACCENT_MASK

			letter != 0 && !event.isCtrlPressed -> {
				val accented = KeyCharacterMap.getDeadChar(accent, letter) // 0 for none

				accent = 0
				type(String(Character.toChars(if (accented == 0) letter else accented)))
			}

			event.getUnicodeChar(0) > 0 -> press(Input.Key(event.getUnicodeChar(0), mod))
			else -> return super.onKeyDown(code, event)
		}

		return true
	}

	/** Deletes the character before the cursor. */
	private fun delete() {
		if (sent.at == 0) {
			deleteBefore(1)

			return
		}

		line.delete(sent.at - charactersOf(line.take(sent.at)).last().length, sent.at)
		sync()
	}

	/** Deletes [count] characters before the line, and has it go on from what the session shows then. */
	private fun deleteBefore(count: Int) {
		onInput(Input.Text(backspace(count)))
		fresh = true
	}

	private fun type(text: String) {
		if (!pressed(text)) {
			line.replace(sent.at, sent.at, text)
			sync()
		}
	}

	/** Whether [text] was pressed as a key of its own rather than typed. */
	private fun pressed(text: String): Boolean {
		when {
			text == "\n" -> press(Input.Key(ENTER))
			'\n' in text -> press(Input.Paste(text))
			ctrl && text.length == 1 -> press(Input.Key(text.lowercase().first().code))
			else -> return false
		}

		return true
	}

	private inner class Connection : BaseInputConnection(this, true) {
		private var batches = 0

		override fun getEditable(): Editable = line

		override fun beginBatchEdit(): Boolean {
			batches++

			return true
		}

		override fun endBatchEdit(): Boolean {
			batches--

			if (batches == 0) {
				sync()
			}

			return batches > 0
		}

		/** What the keyboard was composing is in the line by now, its newlines too. */
		private val composing get() = getComposingSpanStart(line) >= 0

		override fun commitText(text: CharSequence, cursor: Int): Boolean =
			(!composing && pressed(text.toString())) || super.commitText(text, cursor)

		override fun setComposingText(text: CharSequence, cursor: Int): Boolean =
			('\n' !in text && pressed(text.toString())) || super.setComposingText(text, cursor)

		override fun setSelection(start: Int, end: Int): Boolean {
			beginBatchEdit()
			super.setSelection(start, end)
			endBatchEdit()

			return true
		}

		override fun deleteSurroundingText(before: Int, after: Int): Boolean {
			val missing = before - Selection.getSelectionStart(line)
			val deleted = super.deleteSurroundingText(before, after)

			if (missing > 0) {
				deleteBefore(missing)
			}

			return deleted
		}

		override fun performContextMenuAction(id: Int): Boolean {
			if (id != android.R.id.paste && id != android.R.id.pasteAsPlainText) {
				return super.performContextMenuAction(id)
			}

			paste()

			return true
		}
	}
}
