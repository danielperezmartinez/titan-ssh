package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.config.ClipboardMode
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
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
 * What was copied on the host, as far as this device knows: its [kind] (`AppsCodec.CLIP_TEXT` or
 * `CLIP_IMAGE`) and [size] in bytes, never its content. [here]: this device's clipboard took it.
 */
data class HostClip(val kind: Int, val size: Long, val here: Boolean = false)

/**
 * What this device's clipboard holds, to show in the clipboard panel: the start of its [text] of
 * [textLength] characters, or its image as a [png] (or [tooBig] to go). [stamp] changes with each copy.
 */
class LocalClip(
    val stamp: String,
    val kinds: Int,
    val text: String? = null,
    val textLength: Int = 0,
    val png: ByteArray? = null,
    val tooBig: Boolean = false,
) {
    // Never the content: it may be a password.
    override fun toString() = "LocalClip(kinds=$kinds)"
}

/** Content on its way between the clipboards: to the host ([toHost]) or from it, [done] of [total] bytes. */
data class ClipTransfer(val toHost: Boolean, val done: Long, val total: Long)

/**
 * A session's side of the shared clipboard: of a remote apps session (ADR-0036)
 * and of a remote desktop's (ADR-0038), text and, with an agent of version 6 on,
 * images. In [ClipboardMode.AUTO]:
 *
 * - When one of its windows takes the focus and something new was copied here,
 *   the agent is told (`APPS_CLIP_OFFER`), not what it is. The content goes
 *   only when an app of the host pastes it (`APPS_CLIP_GET`), and is empty if
 *   something else was copied here since, away from the session's windows.
 * - What is copied in one of its windows on the host (`APPS_CLIP_TEXT`, or an
 *   `APPS_CLIP_OFFER` of an image, asked for piece by piece) replaces this
 *   clipboard while the user is in them, or has just left.
 *
 * In [ClipboardMode.MANUAL] each keeps its own: the host only offers what was
 * copied there ([host], its kind and size), and nothing crosses until the user
 * picks it in the clipboard panel: [sendToHost] or [bring]. An agent that does
 * not keep to that (`AppsCodec.READY_CLIP_MANUAL`) shares nothing.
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
    /** How it is shared; [ClipboardMode.OFF] sessions have none. */
    val mode: ClipboardMode = ClipboardMode.AUTO,
    local: () -> LocalClipboard = ::createLocalClipboard,
) {
    private val local by lazy(local)

    private sealed interface Event {
        data object Connecting : Event
        data class Ready(val shared: Boolean, val images: Boolean, val manual: Boolean) : Event
        data class Focus(val window: Long, val on: Boolean) : Event
        data class Frame(val frame: AppsFrame) : Event
        class SendToHost(val done: CompletableDeferred<Boolean>) : Event
        data object Bring : Event
    }

    private val events = Channel<Event>(Channel.UNLIMITED)

    /** Content on its way: [bytes] holds it whole from the start, [have] of them here. */
    private class Transfer(val id: Long, val bytes: ByteArray, val kind: Int = AppsCodec.CLIP_IMAGE, var have: Int = 0) {
        /** The size of the last piece sent, and when it went. */
        var piece = 0
        var sent: TimeMark? = null
    }

    /** What the host offered last: [id] is the agent's, to ask for it. */
    private class Offered(val id: Long, val kind: Int, val total: Long)

    private val manual = mode == ClipboardMode.MANUAL

    // The state below is [run]'s only.
    private val focused = mutableSetOf<Long>()
    private var left: TimeMark? = null
    private var shared = false
    @Volatile
    private var images = false
    private var offered: String? = null

    /** The image an app of the host is pasting. */
    private var giving: Transfer? = null

    /** What was copied on the host, on its way here. */
    private var taking: Transfer? = null

    /** What the host has to give: its last offer, or (automatic) the text it sent. */
    private var hostOffer: Offered? = null
    private var hostText: String? = null

    private val hostState = MutableStateFlow<HostClip?>(null)
    private val transferState = MutableStateFlow<ClipTransfer?>(null)
    private val sharedState = MutableStateFlow(false)

    /** What was copied on the host, without its content. */
    val host: StateFlow<HostClip?> = hostState.asStateFlow()

    /** What is on its way between the clipboards now. */
    val transfer: StateFlow<ClipTransfer?> = transferState.asStateFlow()

    /** Whether the agent shares the clipboard on this connection, in this [mode]. */
    val active: StateFlow<Boolean> = sharedState.asStateFlow()

    private val panelState = MutableStateFlow(false)

    /** Whether the clipboard panel is open, wherever the session's view shows it. */
    val panelOpen: StateFlow<Boolean> = panelState.asStateFlow()

    /** Opens the clipboard panel, or closes it with [open] false. */
    fun showPanel(open: Boolean = !panelState.value) {
        panelState.value = open
    }

    /** What this device's clipboard holds now, without reading it: its stamp changes with each copy. */
    suspend fun localStamp(): String? = withContext(io) { runCatching { local.state() }.getOrNull()?.stamp }

    /** What this device's clipboard holds now, read to show it; null with nothing. Never sent anywhere. */
    suspend fun localPreview(): LocalClip? = withContext(io) {
        val now = runCatching { local.state() }.getOrNull() ?: return@withContext null
        if (now.kinds and AppsCodec.CLIP_IMAGE != 0) {
            when (val image = runCatching { local.readImage() }.getOrDefault(ClipImage.None)) {
                is ClipImage.Png -> return@withContext LocalClip(now.stamp, now.kinds, png = image.bytes)
                ClipImage.TooBig -> return@withContext LocalClip(now.stamp, now.kinds, tooBig = true)
                ClipImage.None -> Unit
            }
        }
        val text = runCatching { local.read() }.getOrNull() ?: return@withContext LocalClip(now.stamp, now.kinds)
        LocalClip(now.stamp, now.kinds, text = text.take(PREVIEW_CHARS), textLength = text.length)
    }

    /** The window [key] of this device took the focus, or lost it. */
    fun focus(key: Long, on: Boolean) {
        events.trySend(Event.Focus(key, on))
    }

    /** Whether an app of the host can paste an image of this clipboard now: typing its text is no use then. */
    fun hasImageOnly(): Boolean =
        images && runCatching { local.state() }.getOrNull()?.kinds == AppsCodec.CLIP_IMAGE

    /**
     * "Pegar en el host": the host's clipboard holds what this one does from now on, its content
     * going when an app of the host pastes it. False when there is nothing to give, or it is not shared.
     */
    suspend fun sendToHost(): Boolean {
        val done = CompletableDeferred<Boolean>()
        events.send(Event.SendToHost(done))
        return done.await()
    }

    /** "Traer a este PC": what was copied on the host comes to this clipboard. */
    fun bring() {
        events.trySend(Event.Bring)
    }

    internal fun connecting() {
        events.trySend(Event.Connecting)
    }

    /**
     * The agent answered: it shares the clipboard, [images] too, and keeps to the manual mode
     * ([manual], `AppsCodec.READY_CLIP_MANUAL`). A remote apps session calls it from `APPS_READY`.
     */
    fun ready(shared: Boolean, images: Boolean, manual: Boolean) {
        events.trySend(Event.Ready(shared, images, manual))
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
                hostOffer = null
                hostText = null
                hostState.value = null
                transferState.value = null
                sharedState.value = false
            }
            is Event.Ready -> ready(e)
            is Event.Focus -> {
                if (e.on) {
                    focused += e.window
                    if (!manual) offer()
                } else if (focused.remove(e.window) && focused.isEmpty()) {
                    left = clock.markNow()
                }
            }
            is Event.SendToHost -> e.done.complete(offer(again = true))
            Event.Bring -> bringNow()
            is Event.Frame -> when (val f = e.frame) {
                is AppsFrame.Ready -> ready(
                    Event.Ready(
                        shared = f.flags and AppsCodec.READY_CLIPBOARD != 0,
                        images = f.version >= AppsCodec.CLIP_IMAGE_VERSION,
                        manual = f.flags and AppsCodec.READY_CLIP_MANUAL != 0,
                    ),
                )
                is AppsFrame.ClipGet ->
                    if (f.kind == AppsCodec.CLIP_IMAGE) give(f) else send(AppsFrame.ClipText(pasted()))
                is AppsFrame.ClipText -> copied(f.text)
                is AppsFrame.ClipOffer -> take(f)
                is AppsFrame.ClipData -> piece(f)
                else -> Unit
            }
        }
    }

    private fun ready(e: Event.Ready) {
        shared = e.shared && (!manual || e.manual)
        images = shared && e.images
        sharedState.value = shared
        if (e.shared && manual && !e.manual) {
            notify("El agente del destino no admite el portapapeles manual: actualízalo para compartirlo.")
        }
        if (focused.isNotEmpty() && !manual) offer()
    }

    /**
     * Tells the host something new was copied here, or with [again] whatever is here; whether it did.
     */
    private fun offer(again: Boolean = false): Boolean {
        if (!shared) return false
        val now = runCatching { local.state() }.getOrNull() ?: return false
        if (!again && (now.origin == session || now.stamp == offered)) return false
        val kinds = if (images) now.kinds else now.kinds and AppsCodec.CLIP_TEXT
        if (kinds == 0) return false
        offered = now.stamp
        send(AppsFrame.ClipOffer(if (images) kinds else 0))
        // The host's clipboard is this one's from now on: what was copied there is gone.
        hostOffer = null
        hostText = null
        hostState.value = null
        return true
    }

    /**
     * Whether what this clipboard holds now may go to the host: it was offered, or (automatic) the
     * user is in the windows.
     */
    private fun mayPaste(): Boolean {
        val now = runCatching { local.state() }.getOrNull() ?: return false
        return now.stamp == offered || (!manual && focused.isNotEmpty())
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
            transferState.value = null
            return
        }
        val from = f.from.toInt()
        image.piece = pieceSize(image.piece, image.sent?.elapsedNow()?.inWholeMilliseconds ?: 0)
        image.sent = clock.markNow()
        val end = minOf(from + image.piece, image.bytes.size)
        send(AppsFrame.ClipData(f.id, image.bytes.size.toLong(), f.from, image.bytes.copyOfRange(from, end)))
        if (end == image.bytes.size) {
            giving = null
            transferState.value = null
        } else {
            transferState.value = ClipTransfer(toHost = true, done = end.toLong(), total = image.bytes.size.toLong())
        }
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

    /** Whether a copy made on the host comes to this clipboard on its own now. */
    private fun here(): Boolean =
        shared && !manual &&
            (focused.isNotEmpty() || left?.let { it.elapsedNow().inWholeMilliseconds < JUST_LEFT_MILLIS } == true)

    /** Text copied on the host, sent whole: an agent's in automatic mode. */
    private fun copied(text: String) {
        taking = null
        hostOffer = null
        transferState.value = null
        // A manual session does not take text it did not ask for, even from an agent that sends it.
        if (!shared || manual || text.isEmpty()) {
            hostText = null
            return
        }
        val size = text.encodeToByteArray().size.toLong()
        if (!here()) {
            // Kept for the panel's "Traer": it crossed already.
            hostText = text
            hostState.value = HostClip(AppsCodec.CLIP_TEXT, size)
            return
        }
        hostText = null
        runCatching { local.write(text, session) }
        hostState.value = HostClip(AppsCodec.CLIP_TEXT, size, here = true)
        // The host's clipboard is no longer the one offered: the same text copied here again is new to it.
        offered = null
    }

    private fun take(f: AppsFrame.ClipOffer) {
        taking = null
        hostText = null
        transferState.value = null
        val kind = when {
            f.kinds and AppsCodec.CLIP_IMAGE != 0 -> AppsCodec.CLIP_IMAGE
            f.kinds and AppsCodec.CLIP_TEXT != 0 && manual -> AppsCodec.CLIP_TEXT
            else -> 0
        }
        val max = if (kind == AppsCodec.CLIP_TEXT) AppsCodec.MAX_CLIP_TEXT else AppsCodec.MAX_CLIP_IMAGE
        if (!shared || kind == 0 || f.total !in 1..max.toLong()) {
            hostOffer = null
            return
        }
        hostOffer = Offered(f.id, kind, f.total)
        hostState.value = HostClip(kind, f.total)
        if (here()) bringNow()
    }

    /** Asks the host for what it offered, or writes here the text it sent. */
    private fun bringNow() {
        if (!shared || taking != null) return
        hostText?.let { text ->
            hostText = null
            runCatching { local.write(text, session) }
            hostState.value = hostState.value?.copy(here = true)
            offered = null
            return
        }
        val o = hostOffer ?: return
        taking = Transfer(o.id, ByteArray(o.total.toInt()), o.kind)
        transferState.value = ClipTransfer(toHost = false, done = 0, total = o.total)
        send(AppsFrame.ClipGet(o.kind, o.id))
    }

    private fun piece(f: AppsFrame.ClipData) {
        val t = taking?.takeIf { it.id == f.id } ?: return
        if (f.total != t.bytes.size.toLong() || f.from != t.have.toLong() || f.bytes.isEmpty() || f.bytes.size > t.bytes.size - t.have) {
            // The host copied something else meanwhile, or does not keep to the protocol.
            taking = null
            transferState.value = null
            if (f.total == 0L) {
                hostOffer = null
                hostState.value = null
                if (manual) notify("Lo copiado en el destino ya no está: vuelve a copiarlo allí.")
            }
            return
        }
        f.bytes.copyInto(t.bytes, t.have)
        t.have += f.bytes.size
        if (t.have < t.bytes.size) {
            transferState.value = ClipTransfer(toHost = false, done = t.have.toLong(), total = t.bytes.size.toLong())
            send(AppsFrame.ClipGet(t.kind, t.id, t.have.toLong()))
            return
        }
        taking = null
        // A manual agent keeps it until the next copy, to bring again.
        if (!manual) hostOffer = null
        transferState.value = null
        if (if (t.kind == AppsCodec.CLIP_TEXT) keepText(t.bytes) else keepImage(t.bytes)) {
            hostState.value = hostState.value?.copy(here = true)
            offered = null
        }
    }

    private fun keepText(bytes: ByteArray): Boolean {
        runCatching { local.write(bytes.decodeToString(), session) }.onFailure {
            notify("No se ha podido traer el texto copiado en el destino.")
            return false
        }
        return true
    }

    private fun keepImage(bytes: ByteArray): Boolean {
        val (width, height) = pngSize(bytes) ?: return false
        if (width > MAX_CLIP_PIXELS || height > MAX_CLIP_PIXELS || width * height > MAX_CLIP_PIXELS) {
            notify("La imagen copiada en el destino es demasiado grande para traerla.")
            return false
        }
        if (!runCatching { local.writeImage(bytes, session) }.getOrDefault(false)) {
            notify("No se ha podido traer la imagen copiada en el destino.")
            return false
        }
        return true
    }

    private companion object {
        /** How long after leaving the windows a copy made in them still comes: it crosses the network. */
        const val JUST_LEFT_MILLIS = 3_000L

        /** How much of a text the panel shows. */
        const val PREVIEW_CHARS = 400
    }
}
