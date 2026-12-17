package io.github.danielperezmartinez.titanssh.terminal

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.withContext
import kotlin.concurrent.Volatile
import kotlin.time.TimeMark
import kotlin.time.TimeSource

/** This device's clipboard, text and images. Its calls may block. */
interface LocalClipboard {
    /** What it holds now, without taking the content where the system tells the user of it; null with neither text nor image. */
    fun state(): ClipState?

    /** The text it holds, or null when there is none or the system does not let the app read it now. */
    fun read(): String?

    /** The image it holds, as a PNG, or why there is none to give. */
    fun readImage(): ClipImage

    /** Holds [text] from now on, which came from the session [origin]. */
    fun write(text: String, origin: String)

    /** Holds the image [png] from now on, which came from the session [origin]; false if it is not one. */
    fun writeImage(png: ByteArray, origin: String): Boolean
}

/** What [LocalClipboard.readImage] gives. */
sealed interface ClipImage {
    class Png(val bytes: ByteArray) : ClipImage

    /** More than [AppsCodec.MAX_CLIP_IMAGE] bytes or [MAX_CLIP_PIXELS] pixels. */
    data object TooBig : ClipImage
    data object None : ClipImage
}

/**
 * [stamp] changes with each copy; [origin] is the session a [LocalClipboard.write] named, null for any
 * other copy. [kinds] are `AppsCodec.CLIP_*` bits.
 */
data class ClipState(val stamp: String, val origin: String?, val kinds: Int = AppsCodec.CLIP_TEXT)

expect fun createLocalClipboard(): LocalClipboard

/** The most pixels of an image that goes between the clipboards: what a small PNG may unfold to. */
const val MAX_CLIP_PIXELS = 50_000_000L

/** The size a PNG says it has in its header, or null if [png] is not one. */
internal fun pngSize(png: ByteArray): Pair<Long, Long>? {
    if (png.size < 24 || PNG_HEADER.indices.any { png[it] != PNG_HEADER[it] }) return null
    fun u32(at: Int) = (0 until 4).fold(0L) { n, i -> (n shl 8) or (png[at + i].toLong() and 0xFF) }
    return (u32(16) to u32(20)).takeIf { (w, h) -> w > 0 && h > 0 }
}

private val PNG_HEADER = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A)

/**
 * How long the next piece of an image may be, after one of [last] bytes (0 at the start) whose next was
 * asked for [tookMillis] later: as much as the link takes in well under a second, as the input waits
 * behind it. The agent does the same (`pieceSize` in `agent/internal/apps/clipboard.go`).
 */
internal fun pieceSize(last: Int, tookMillis: Long): Int = when {
    last == 0 -> 64 * 1024
    tookMillis < 200 -> minOf(2 * last, AppsCodec.CLIP_PIECE)
    tookMillis > 600 -> maxOf(last / 2, 32 * 1024)
    else -> last
}

/**
 * A remote apps session's side of the shared clipboard (ADR-0036), text and,
 * with an agent of version 6 on, images (ADR-0038):
 *
 * - When one of its windows takes the focus and something new was copied here,
 *   the agent is told (`APPS_CLIP_OFFER`), not what it is. The content goes
 *   only when an app of the host pastes it (`APPS_CLIP_GET`), and is empty if
 *   something else was copied here since, away from the session's windows.
 * - What is copied in one of its windows on the host (`APPS_CLIP_TEXT`, or an
 *   `APPS_CLIP_OFFER` of an image, asked for piece by piece) replaces this
 *   clipboard while the user is in them, or has just left.
 *
 * A copy does not go back to the session it came from, so the two clipboards
 * do not chase each other. Nothing here may log the content.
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

    /** An image on its way: [bytes] holds it whole from the start, [have] of them here. */
    private class Transfer(val id: Long, val bytes: ByteArray, var have: Int = 0) {
        /** The size of the last piece sent, and when it went. */
        var piece = 0
        var sent: TimeMark? = null
    }

    // The state below is [run]'s only.
    private val focused = mutableSetOf<Long>()
    private var left: TimeMark? = null
    private var shared = false
    @Volatile
    private var images = false
    private var offered: String? = null

    /** The image an app of the host is pasting. */
    private var giving: Transfer? = null

    /** The image copied on the host. */
    private var taking: Transfer? = null

    /** The window [key] of this device took the focus, or lost it. */
    fun focus(key: Long, on: Boolean) {
        events.trySend(Event.Focus(key, on))
    }

    /** Whether an app of the host can paste an image of this clipboard now: typing its text is no use then. */
    fun hasImageOnly(): Boolean =
        images && runCatching { local.state() }.getOrNull()?.kinds == AppsCodec.CLIP_IMAGE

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
                images = false
                offered = null
                giving = null
                taking = null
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
                    images = shared && f.version >= AppsCodec.CLIP_IMAGE_VERSION
                    if (focused.isNotEmpty()) offer()
                }
                is AppsFrame.ClipGet ->
                    if (f.kind == AppsCodec.CLIP_IMAGE) give(f) else send(AppsFrame.ClipText(pasted()))
                is AppsFrame.ClipText -> copied(f.text)
                is AppsFrame.ClipOffer -> take(f)
                is AppsFrame.ClipData -> piece(f)
                else -> Unit
            }
        }
    }

    private fun offer() {
        if (!shared) return
        val now = runCatching { local.state() }.getOrNull() ?: return
        if (now.origin == session || now.stamp == offered) return
        val kinds = if (images) now.kinds else now.kinds and AppsCodec.CLIP_TEXT
        if (kinds == 0) return
        offered = now.stamp
        send(AppsFrame.ClipOffer(if (images) kinds else 0))
    }

    /** Whether what this clipboard holds now may go to the host: it was offered, or the user is in the windows. */
    private fun mayPaste(): Boolean {
        val now = runCatching { local.state() }.getOrNull() ?: return false
        return now.stamp == offered || focused.isNotEmpty()
    }

    private fun pasted(): String {
        if (!mayPaste()) return ""
        val text = runCatching { local.read() }.getOrNull() ?: return ""
        if (text.encodeToByteArray().size > AppsCodec.MAX_CLIP_TEXT) {
            notify("El texto copiado es demasiado largo para pegarlo en el destino (máximo 1 MB).")
            return ""
        }
        return text
    }

    /** Sends the piece of the image the host asks for; it is read at the first. */
    private fun give(f: AppsFrame.ClipGet) {
        if (f.from == 0L) giving = pastedImage()?.let { Transfer(f.id, it) }
        val image = giving?.takeIf { it.id == f.id && f.from < it.bytes.size }
        if (image == null) {
            send(AppsFrame.ClipData(f.id, 0, f.from, ByteArray(0)))
            return
        }
        val from = f.from.toInt()
        image.piece = pieceSize(image.piece, image.sent?.elapsedNow()?.inWholeMilliseconds ?: 0)
        image.sent = clock.markNow()
        val end = minOf(from + image.piece, image.bytes.size)
        send(AppsFrame.ClipData(f.id, image.bytes.size.toLong(), f.from, image.bytes.copyOfRange(from, end)))
        if (end == image.bytes.size) giving = null
    }

    private fun pastedImage(): ByteArray? {
        if (!mayPaste()) return null
        return when (val image = runCatching { local.readImage() }.getOrDefault(ClipImage.None)) {
            is ClipImage.Png -> image.bytes
            ClipImage.TooBig -> {
                notify("La imagen copiada es demasiado grande para pegarla en el destino (máximo 32 MB en PNG).")
                null
            }
            ClipImage.None -> null
        }
    }

    /** Whether a copy made on the host is for this clipboard now. */
    private fun here(): Boolean =
        shared && (focused.isNotEmpty() || left?.let { it.elapsedNow().inWholeMilliseconds < JUST_LEFT_MILLIS } == true)

    private fun copied(text: String) {
        taking = null
        if (!here() || text.isEmpty()) return
        runCatching { local.write(text, session) }
        // The host's clipboard is no longer the one offered: the same text copied here again is new to it.
        offered = null
    }

    private fun take(f: AppsFrame.ClipOffer) {
        taking = null
        if (!here() || f.kinds and AppsCodec.CLIP_IMAGE == 0 || f.total !in 1..AppsCodec.MAX_CLIP_IMAGE.toLong()) return
        taking = Transfer(f.id, ByteArray(f.total.toInt()))
        send(AppsFrame.ClipGet(AppsCodec.CLIP_IMAGE, f.id))
    }

    private fun piece(f: AppsFrame.ClipData) {
        val t = taking?.takeIf { it.id == f.id } ?: return
        if (f.total != t.bytes.size.toLong() || f.from != t.have.toLong() || f.bytes.isEmpty() || f.bytes.size > t.bytes.size - t.have) {
            // The host copied something else meanwhile, or does not keep to the protocol.
            taking = null
            return
        }
        f.bytes.copyInto(t.bytes, t.have)
        t.have += f.bytes.size
        if (t.have < t.bytes.size) {
            send(AppsFrame.ClipGet(AppsCodec.CLIP_IMAGE, t.id, t.have.toLong()))
            return
        }
        taking = null
        val (width, height) = pngSize(t.bytes) ?: return
        if (width > MAX_CLIP_PIXELS || height > MAX_CLIP_PIXELS || width * height > MAX_CLIP_PIXELS) {
            notify("La imagen copiada en el destino es demasiado grande para traerla.")
            return
        }
        if (!runCatching { local.writeImage(t.bytes, session) }.getOrDefault(false)) {
            notify("No se ha podido traer la imagen copiada en el destino.")
        }
        offered = null
    }

    private companion object {
        /** How long after leaving the windows a copy made in them still comes: it crosses the network. */
        const val JUST_LEFT_MILLIS = 3_000L
    }
}
