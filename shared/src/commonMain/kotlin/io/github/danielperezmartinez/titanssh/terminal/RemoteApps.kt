package io.github.danielperezmartinez.titanssh.terminal

import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** One app of the destination's catalog (ADR-0034), as `titan-agent --apps` lists it. */
@Serializable
data class RemoteCatalogApp(
    val id: String,
    val name: String = id,
    val wmClass: String? = null,
    /** The icon file, base64, of [iconType] `png` or `svg`; null when it has none. */
    val icon: String? = null,
    val iconType: String? = null,
)

/**
 * A window of a remote app as the client shows it (ADR-0034).
 *
 * [key] is the client's own id for it, which outlives a reconnection; the
 * agent's [number] for it changes with each connection, and is 0 while the
 * window is [stale]: from before a drop, showing its last image until the new
 * connection announces it again (or [RemoteApps.dropStale] closes it).
 */
data class RemoteAppWindow(
    val key: Long,
    val number: Long,
    val appId: String,
    val title: String,
    /** The [key] of the window it belongs to (a dialog's owner), or null. */
    val parentKey: Long? = null,
    val active: Boolean = false,
    val dialog: Boolean = false,
    /** The app draws its own title bar (or has none): this window goes without one too. */
    val bare: Boolean = false,
    /** The size of the frames the agent sends, decoration and popups included. */
    val frameWidth: Int = 0,
    val frameHeight: Int = 0,
    /** Where the window's client area is inside the frame. */
    val content: AppsRect = AppsRect(0, 0, 0, 0),
    /** The popups (menus) of the frame outside the client area. */
    val shape: List<AppsRect> = emptyList(),
    /** The frame as of the last whole one; null until the first. */
    val surface: ScreenSurface? = null,
    /** Counts the frames shown, so the UI redraws on each one. */
    val frame: Long = 0,
    val stale: Boolean = false,
    /** Pixels of the frame per logical pixel of the host. */
    val scale: Float = 1f,
)

/**
 * The pointer's image as the destination shows it over a window: [argb]
 * (straight alpha) of [width]×[height], pointing at ([hotX], [hotY]).
 */
class RemotePointer(val width: Int, val height: Int, val hotX: Int, val hotY: Int, val argb: IntArray)

/** [action] (`AppsCodec.ACTION_*`) happened to the window [key]. */
data class RemoteWindowAction(val key: Long, val action: Int)

/**
 * The client's copy of a remote apps session's windows (ADR-0034). [apply]
 * takes the agent's frames as they arrive; like [RemoteScreen], a window's
 * tiles reach its [ScreenSurface] only at its frame's end, so a window never
 * shows half a frame.
 *
 * Driven by one reader; the flows are safe to collect from anywhere.
 */
class RemoteApps(
    /** The clipboard shared with the host, null if the session does not share it. */
    val clipboard: RemoteClipboard? = null,
    private val newSurface: (width: Int, height: Int) -> ScreenSurface,
    /** What the user drops on the windows (ADR-0039), null if the session does not let it. */
    val drop: RemoteDrop? = null,
) {
    private val _windows = MutableStateFlow<List<RemoteAppWindow>>(emptyList())

    /** The open windows, in the order they appeared. */
    val windows: StateFlow<List<RemoteAppWindow>> = _windows.asStateFlow()

    private val _catalog = MutableStateFlow<List<RemoteCatalogApp>?>(null)

    /** The destination's apps, once the agent sent them; null before. */
    val catalog: StateFlow<List<RemoteCatalogApp>?> = _catalog.asStateFlow()

    private val _notice = MutableStateFlow<String?>(null)

    /** The agent's last notice (`<code> <message>`), e.g. a launch that failed. */
    val notice: StateFlow<String?> = _notice.asStateFlow()

    private val _ready = MutableStateFlow<AppsFrame.Ready?>(null)

    /** What the agent of this connection said it can do; null before, and with an agent older than version 4. */
    val ready: StateFlow<AppsFrame.Ready?> = _ready.asStateFlow()

    private val _shownOnHost = MutableStateFlow(false)

    /** The host's key brought the hidden windows to its monitors (ADR-0037); outlives a reconnection. */
    val shownOnHost: StateFlow<Boolean> = _shownOnHost.asStateFlow()

    /** The user chose here what is hidden: that counts again, not the host's key. */
    internal fun forgetShownOnHost() {
        _shownOnHost.value = false
    }

    private val _cursor = MutableStateFlow<RemotePointer?>(null)

    /** The pointer's image over the destination's windows, null until the agent sends one. */
    val cursor: StateFlow<RemotePointer?> = _cursor.asStateFlow()

    private val _actions = MutableSharedFlow<RemoteWindowAction>(extraBufferCapacity = 64)

    /** What the use of an app did to its window on the host, for the client's window to do too. */
    val actions: SharedFlow<RemoteWindowAction> = _actions.asSharedFlow()

    /** Pixels and pending damage of each window, by key; the reader's only. */
    private class Pixels(val width: Int, val height: Int, val surface: ScreenSurface) {
        val argb = IntArray(width * height) { OPAQUE_BLACK }
        var x0 = Int.MAX_VALUE
        var y0 = Int.MAX_VALUE
        var x1 = 0
        var y1 = 0
    }

    private val pixels = HashMap<Long, Pixels>()
    private var nextKey = 1L

    /** A new connection starts: every window is from before it until announced again. */
    fun connectionStarted() {
        _ready.value = null
        clipboard?.connecting()
        drop?.connecting()
        _windows.update { list -> list.map { it.copy(number = 0, stale = true) } }
    }

    /** Closes the windows the new connection did not announce again. */
    fun dropStale() {
        val gone = _windows.value.filter { it.stale }.map { it.key }.toSet()
        if (gone.isEmpty()) return
        gone.forEach { pixels.remove(it) }
        _windows.update { list -> list.filterNot { it.key in gone } }
    }

    /** Forgets every window: the session ended. */
    fun clear() {
        pixels.clear()
        _windows.value = emptyList()
    }

    /** Shows [text] as a notice. */
    internal fun notify(text: String) {
        _notice.value = text
    }

    /** Takes away the shown notice. */
    fun dismissNotice() {
        _notice.value = null
    }

    /** The agent's number for the window [key] in this connection, or null while it has none. */
    fun numberOf(key: Long): Long? = _windows.value.firstOrNull { it.key == key }?.number?.takeIf { it != 0L }

    private fun cursorShape(c: AgentFrame.CursorShape) {
        if (c.width <= 0 || c.height <= 0 || c.width > MAX_CURSOR || c.height > MAX_CURSOR) return
        val raw = inflateExactly(c.data, c.width * c.height * 4)
        val argb = IntArray(c.width * c.height) { i ->
            ((raw[i * 4].toInt() and 0xFF) shl 24) or ((raw[i * 4 + 1].toInt() and 0xFF) shl 16) or
                ((raw[i * 4 + 2].toInt() and 0xFF) shl 8) or (raw[i * 4 + 3].toInt() and 0xFF)
        }
        _cursor.value = RemotePointer(c.width, c.height, c.hotX.coerceIn(0, c.width - 1), c.hotY.coerceIn(0, c.height - 1), argb)
    }

    /** Applies [frame]; returns the acknowledgement to send when it ended a window's frame. */
    fun apply(frame: AgentFrame): AppsFrame.Ack? {
        when (frame) {
            is AppsFrame.Catalog -> _catalog.value = parseCatalog(frame.json)
            is AppsFrame.Notice -> _notice.value = frame.text
            is AppsFrame.Ready -> {
                _ready.value = frame
                clipboard?.receive(frame)
                drop?.ready(frame.flags)
            }
            is AppsFrame.Shown -> _shownOnHost.value = frame.shown
            is AppsFrame.ClipGet, is AppsFrame.ClipText, is AppsFrame.ClipOffer, is AppsFrame.ClipData -> clipboard?.receive(frame)
            is DropFrame -> drop?.receive(frame)
            is AgentFrame.CursorShape -> cursorShape(frame)
            is AppsFrame.Window -> window(frame)
            is AppsFrame.WindowGone -> {
                val key = keyOf(frame.window) ?: return null
                pixels.remove(key)
                _windows.update { list -> list.filterNot { it.key == key } }
            }
            is AppsFrame.Action -> keyOf(frame.window)?.let { _actions.tryEmit(RemoteWindowAction(it, frame.action)) }
            is AppsFrame.Size -> size(frame)
            is AppsFrame.Shape -> {
                val key = keyOf(frame.window) ?: return null
                // Shown with the frame that follows, which is drawn with it.
                pendingShape[key] = frame.rects
            }
            is AppsFrame.Tile -> {
                val key = keyOf(frame.window) ?: return null
                val px = pixels[key] ?: return null
                val t = frame.tile
                drawTile(t, px.argb, px.width, px.height)
                px.x0 = minOf(px.x0, t.x)
                px.y0 = minOf(px.y0, t.y)
                px.x1 = maxOf(px.x1, t.x + t.width)
                px.y1 = maxOf(px.y1, t.y + t.height)
            }
            is AppsFrame.FrameEnd -> {
                // A window gone meanwhile still acknowledges: the agent stops it anyway.
                val key = keyOf(frame.window) ?: return AppsFrame.Ack(frame.window, frame.seq)
                flush(key)
                return AppsFrame.Ack(frame.window, frame.seq)
            }
            else -> Unit
        }
        return null
    }

    private val pendingShape = HashMap<Long, List<AppsRect>>()

    private fun keyOf(number: Long): Long? = _windows.value.firstOrNull { it.number == number && !it.stale }?.key

    private fun window(f: AppsFrame.Window) {
        val list = _windows.value
        val parentKey = if (f.parent == 0L) null else keyOf(f.parent)
        val active = f.flags and AppsCodec.WINDOW_ACTIVE != 0
        val dialog = f.flags and AppsCodec.WINDOW_DIALOG != 0
        val bare = f.flags and AppsCodec.WINDOW_BARE != 0
        val known = list.firstOrNull { it.number == f.window && !it.stale }
        if (known != null) {
            _windows.value = list.map {
                if (it.key == known.key) it.copy(title = f.title, appId = f.appId, parentKey = parentKey, active = active, dialog = dialog, bare = bare)
                else it
            }
            return
        }
        // After a reconnection, the same window again: same app and title, or else same app.
        val stale = list.firstOrNull { it.stale && it.appId == f.appId && it.title == f.title }
            ?: list.firstOrNull { it.stale && it.appId == f.appId }
        if (stale != null) {
            _windows.value = list.map {
                if (it.key == stale.key) {
                    it.copy(number = f.window, stale = false, title = f.title, parentKey = parentKey, active = active, dialog = dialog, bare = bare)
                } else {
                    it
                }
            }
            return
        }
        _windows.value = list + RemoteAppWindow(
            key = nextKey++,
            number = f.window,
            appId = f.appId,
            title = f.title,
            parentKey = parentKey,
            active = active,
            dialog = dialog,
            bare = bare,
        )
    }

    private fun size(f: AppsFrame.Size) {
        val key = keyOf(f.window) ?: return
        if (f.width <= 0 || f.height <= 0 || f.width > MAX_SIDE || f.height > MAX_SIDE) {
            throw AgentProtocolException("Window size out of range: ${f.width}x${f.height}")
        }
        val content = AppsRect(f.contentX, f.contentY, f.contentW, f.contentH)
        val old = pixels[key]
        if (old == null || old.width != f.width || old.height != f.height) {
            val surface = newSurface(f.width, f.height)
            pixels[key] = Pixels(f.width, f.height, surface)
        }
        // The new size shows with the whole frame that follows.
        pendingSize[key] = NewSize(f.width, f.height, content, if (f.scale > 0) f.scale / AppsCodec.SCALE_UNIT.toFloat() else 1f)
    }

    private class NewSize(val width: Int, val height: Int, val content: AppsRect, val scale: Float)

    private val pendingSize = HashMap<Long, NewSize>()

    private fun flush(key: Long) {
        val px = pixels[key] ?: return
        if (px.x1 > px.x0 && px.y1 > px.y0) {
            px.surface.write(px.argb, px.x0, px.y0, px.x1 - px.x0, px.y1 - px.y0)
        }
        px.x0 = Int.MAX_VALUE
        px.y0 = Int.MAX_VALUE
        px.x1 = 0
        px.y1 = 0
        val size = pendingSize.remove(key)
        val shape = pendingShape.remove(key)
        _windows.update { list ->
            list.map {
                if (it.key != key) return@map it
                var w = it.copy(surface = px.surface, frame = it.frame + 1)
                if (size != null) w = w.copy(frameWidth = size.width, frameHeight = size.height, content = size.content, scale = size.scale)
                if (shape != null) w = w.copy(shape = shape)
                w
            }
        }
    }

    /** The pixel at ([x], [y]) of window [key]'s frame as of the last tile, for tests. */
    internal fun pixelAt(key: Long, x: Int, y: Int): Int = pixels.getValue(key).let { it.argb[y * it.width + x] }

    companion object {
        private const val OPAQUE_BLACK = 0xFF000000.toInt()
        private const val MAX_SIDE = 16384
        private const val MAX_CURSOR = 256

        private val json = Json { ignoreUnknownKeys = true }

        /** The catalog's apps, sorted by name; a catalog it cannot read is empty. */
        internal fun parseCatalog(data: ByteArray): List<RemoteCatalogApp> =
            runCatching { json.decodeFromString<List<RemoteCatalogApp>>(data.decodeToString()) }
                .getOrDefault(emptyList())
                .sortedBy { it.name.lowercase() }
    }
}
