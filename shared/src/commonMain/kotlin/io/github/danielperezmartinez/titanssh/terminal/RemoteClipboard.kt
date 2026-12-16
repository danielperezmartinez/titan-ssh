package io.github.danielperezmartinez.titanssh.terminal

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.withContext
import kotlin.time.TimeMark
import kotlin.time.TimeSource

/** This device's clipboard, text only. Its calls may block. */
interface LocalClipboard {
    /** What it holds now, without taking the text where the system tells the user of it; null without text. */
    fun state(): ClipState?

    /** The text it holds, or null when there is none or the system does not let the app read it now. */
    fun read(): String?

    /** Holds [text] from now on, which came from the session [origin]. */
    fun write(text: String, origin: String)
}

/** [stamp] changes with each copy; [origin] is the session a [LocalClipboard.write] named, null for any other copy. */
data class ClipState(val stamp: String, val origin: String?)

expect fun createLocalClipboard(): LocalClipboard

/**
 * A remote apps session's side of the shared clipboard (ADR-0036), text only:
 *
 * - When one of its windows takes the focus and something new was copied here,
 *   the agent is told (`APPS_CLIP_OFFER`), not what it is. The text goes only
 *   when an app of the host pastes it (`APPS_CLIP_GET`), and is empty if
 *   something else was copied here since, away from the session's windows.
 * - Text copied in one of its windows on the host (`APPS_CLIP_TEXT`) replaces
 *   this clipboard while the user is in them, or has just left.
 *
 * A text does not go back to the session it came from, so the two clipboards
 * do not chase each other. Nothing here may log the text.
 */
class RemoteClipboard(
    private val session: String,
    private val send: (AgentFrame) -> Unit,
    private val notify: (String) -> Unit = {},
    private val io: CoroutineDispatcher = Dispatchers.IO,
    private val clock: TimeSource = TimeSource.Monotonic,
    local: () -> LocalClipboard = ::createLocalClipboard,
) {
    private val local by lazy(local)

    private sealed interface Event {
        data object Connecting : Event
        data class Focus(val window: Long, val on: Boolean) : Event
        data class Frame(val frame: AppsFrame) : Event
    }

    private val events = Channel<Event>(Channel.UNLIMITED)

    // The state below is [run]'s only.
    private val focused = mutableSetOf<Long>()
    private var left: TimeMark? = null
    private var shared = false
    private var offered: String? = null

    /** The window [key] of this device took the focus, or lost it. */
    fun focus(key: Long, on: Boolean) {
        events.trySend(Event.Focus(key, on))
    }

    internal fun connecting() {
        events.trySend(Event.Connecting)
    }

    internal fun receive(frame: AppsFrame) {
        events.trySend(Event.Frame(frame))
    }

    /** Serves the clipboard until cancelled. */
    suspend fun run() {
        for (e in events) withContext(io) { handle(e) }
    }

    private fun handle(e: Event) {
        when (e) {
            Event.Connecting -> {
                shared = false
                offered = null
            }
            is Event.Focus -> {
                if (e.on) {
                    focused += e.window
                    offer()
                } else if (focused.remove(e.window) && focused.isEmpty()) {
                    left = clock.markNow()
                }
            }
            is Event.Frame -> when (val f = e.frame) {
                is AppsFrame.Ready -> {
                    shared = f.flags and AppsCodec.READY_CLIPBOARD != 0
                    if (focused.isNotEmpty()) offer()
                }
                AppsFrame.ClipGet -> send(AppsFrame.ClipText(pasted()))
                is AppsFrame.ClipText -> copied(f.text)
                else -> Unit
            }
        }
    }

    private fun offer() {
        if (!shared) return
        val now = runCatching { local.state() }.getOrNull() ?: return
        if (now.origin == session || now.stamp == offered) return
        offered = now.stamp
        send(AppsFrame.ClipOffer)
    }

    private fun pasted(): String {
        val now = runCatching { local.state() }.getOrNull() ?: return ""
        if (now.stamp != offered && focused.isEmpty()) return ""
        val text = runCatching { local.read() }.getOrNull() ?: return ""
        if (text.encodeToByteArray().size > AppsCodec.MAX_CLIP_TEXT) {
            notify("El texto copiado es demasiado largo para pegarlo en el destino (máximo 1 MB).")
            return ""
        }
        return text
    }

    private fun copied(text: String) {
        val here = focused.isNotEmpty() || left?.let { it.elapsedNow().inWholeMilliseconds < JUST_LEFT_MILLIS } == true
        if (!shared || !here || text.isEmpty()) return
        runCatching { local.write(text, session) }
        // The host's clipboard is no longer the one offered: the same text copied here again is new to it.
        offered = null
    }

    private companion object {
        /** How long after leaving the windows a copy made in them still comes: it crosses the network. */
        const val JUST_LEFT_MILLIS = 3_000L
    }
}
