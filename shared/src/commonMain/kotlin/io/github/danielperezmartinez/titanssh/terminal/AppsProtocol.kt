package io.github.danielperezmartinez.titanssh.terminal

/**
 * Frames of a remote apps session (ADR-0034), on `titan-agent --apps` only:
 * every window of a published app travels on its own as tiles, with its own
 * flow control. Mirror of `agent/internal/protocol/apps.go`, whose test checks
 * the same bytes as `AppsFramesTest`. The input frames (POINTER_BUTTON,
 * SCROLL, TEXT, KEY) travel on the same connection and act on the window the
 * last [AppsFrame.Pointer] or [AppsFrame.Focus] named.
 */
object AppsCodec {
    /** The remote apps protocol version this client speaks. */
    const val VERSION = 7

    /** The first version whose agent understands [AppsFrame.Hide]. */
    const val HIDE_VERSION = 5

    /** The first version whose agent takes and gives images of the clipboard. */
    const val CLIP_IMAGE_VERSION = 6

    /** What a clipboard holds, as bits ([AppsFrame.ClipOffer.kinds], [AppsFrame.ClipGet.kind]). */
    const val CLIP_TEXT = 1
    const val CLIP_IMAGE = 2

    /** The biggest PNG that goes between the clipboards, in bytes. */
    const val MAX_CLIP_IMAGE = 32 * 1024 * 1024

    /** The most bytes of an [AppsFrame.ClipData]. */
    const val CLIP_PIECE = 256 * 1024

    /** APPS_HIDE flag: the host's key had the windows on the monitors. */
    const val HIDE_SHOWN = 1

    /** APPS_HELLO flag (version 2 on): the host's pointer follows a plain hover over the focused window. */
    const val HELLO_HOVER = 1

    /** APPS_HELLO flag: text, and images from version 6 on, go between the two clipboards (ADR-0036, ADR-0038). */
    const val HELLO_CLIPBOARD = 2

    /**
     * APPS_HELLO flag, with [HELLO_CLIPBOARD] (ADR-0038, manual mode): what is copied on the host is
     * offered, text too ([AppsFrame.ClipOffer] with its id and size), never sent unasked; the client
     * asks for it piece by piece as for an image.
     */
    const val HELLO_CLIP_MANUAL = 4

    /** `APPS_HELLO` flag (version 7 on), the client drops on the windows (ADR-0039). */
    const val HELLO_DROP = 8

    /** `APPS_READY` flag: the agent takes the client's drops. */
    const val READY_DROP = 4

    /** The first version that takes drops. */
    const val DROP_VERSION = 7

    /** [AppsFrame.Ready.flags]: the clipboards are shared. */
    const val READY_CLIPBOARD = 1

    /** [AppsFrame.Ready.flags]: the agent keeps to [HELLO_CLIP_MANUAL]. */
    const val READY_CLIP_MANUAL = 2

    /** The longest text that goes between the clipboards, in UTF-8 bytes. */
    const val MAX_CLIP_TEXT = 1024 * 1024

    /** What [AppsFrame.Size.scale] and [AppsFrame.Screen.scale] call a scale of 1. */
    const val SCALE_UNIT = 120

    /** [AppsFrame.Window.flags]: the window has the host's focus. */
    const val WINDOW_ACTIVE = 1

    /** [AppsFrame.Window.flags]: a transient window of its parent (a dialog). */
    const val WINDOW_DIALOG = 2

    /** [AppsFrame.Window.flags]: the host puts no frame on it, the app draws its own title bar (or has none). */
    const val WINDOW_BARE = 4

    /**
     * [AppsFrame.Action.action]: the held press began to move the window. The
     * agent already let go of it; the client moves its own window until the
     * button is up.
     */
    const val ACTION_MOVE = 1
    const val ACTION_MINIMIZE = 2
    const val ACTION_MAXIMIZE = 3

    /** No longer maximized. */
    const val ACTION_RESTORE = 4

    internal fun decode(type: AgentProtocol.Type, p: ByteArray): AgentFrame {
        val need = when (type) {
            AgentProtocol.Type.APPS_HELLO -> 2
            AgentProtocol.Type.APPS_WINDOW -> 11
            AgentProtocol.Type.APPS_SIZE -> 16
            AgentProtocol.Type.APPS_TILE -> 4 + 9
            AgentProtocol.Type.APPS_FRAME_END, AgentProtocol.Type.APPS_ACK,
            AgentProtocol.Type.APPS_POINTER, AgentProtocol.Type.APPS_RESIZE -> 8
            AgentProtocol.Type.APPS_ACTION -> 5
            AgentProtocol.Type.APPS_READY -> 2
            AgentProtocol.Type.APPS_SCREEN -> 10
            AgentProtocol.Type.APPS_HIDE -> 5
            AgentProtocol.Type.APPS_SHOWN -> 1
            AgentProtocol.Type.APPS_CLIP_DATA -> 12
            AgentProtocol.Type.APPS_WINDOW_GONE, AgentProtocol.Type.APPS_FOCUS,
            AgentProtocol.Type.APPS_CLOSE, AgentProtocol.Type.APPS_SHAPE -> 4
            else -> 0
        }
        if (p.size < need) throw AgentProtocolException("Short ${type.name} frame: ${p.size} bytes")
        val window = if (need >= 4) u32(p, 0) else 0L
        return when (type) {
            AgentProtocol.Type.APPS_HELLO -> {
                val version = p[0].toInt() and 0xFF
                val flags = if (version >= 2 && p.size > 2) p[2].toInt() and 0xFF else 0
                val from = if (version >= 2 && p.size > 2) 3 else 2
                AppsFrame.Hello(
                    version,
                    p[1].toInt() and 0xFF,
                    p.copyOfRange(from, p.size).decodeToString().split('\n').filter { it.isNotBlank() },
                    hover = flags and HELLO_HOVER != 0,
                    clipboard = flags and HELLO_CLIPBOARD != 0,
                    clipManual = flags and HELLO_CLIP_MANUAL != 0,
                    drop = flags and HELLO_DROP != 0,
                )
            }
            AgentProtocol.Type.APPS_CATALOG -> AppsFrame.Catalog(p.copyOf())
            AgentProtocol.Type.APPS_WINDOW -> {
                val n = u16(p, 9)
                if (p.size < 11 + n) throw AgentProtocolException("Short APPS_WINDOW app id")
                AppsFrame.Window(
                    window = window,
                    parent = u32(p, 4),
                    flags = p[8].toInt() and 0xFF,
                    appId = p.copyOfRange(11, 11 + n).decodeToString(),
                    title = p.copyOfRange(11 + n, p.size).decodeToString(),
                )
            }
            AgentProtocol.Type.APPS_WINDOW_GONE -> AppsFrame.WindowGone(window)
            AgentProtocol.Type.APPS_SIZE -> AppsFrame.Size(
                window, u16(p, 4), u16(p, 6), u16(p, 8), u16(p, 10), u16(p, 12), u16(p, 14),
                // Agents before version 4 do not tell it.
                scale = if (p.size >= 18) u16(p, 16) else 0,
            )
            AgentProtocol.Type.APPS_TILE -> {
                val t = AgentProtocol.decode(AgentProtocol.Type.SCREEN_TILE, p.copyOfRange(4, p.size)) as AgentFrame.ScreenTile
                AppsFrame.Tile(window, t)
            }
            AgentProtocol.Type.APPS_FRAME_END -> AppsFrame.FrameEnd(window, u32(p, 4))
            AgentProtocol.Type.APPS_ACK -> AppsFrame.Ack(window, u32(p, 4))
            AgentProtocol.Type.APPS_POINTER -> AppsFrame.Pointer(window, u16(p, 4), u16(p, 6))
            AgentProtocol.Type.APPS_FOCUS -> AppsFrame.Focus(window)
            AgentProtocol.Type.APPS_CLOSE -> AppsFrame.Close(window)
            AgentProtocol.Type.APPS_RESIZE -> AppsFrame.Resize(window, u16(p, 4), u16(p, 6))
            AgentProtocol.Type.APPS_LAUNCH -> AppsFrame.Launch(p.decodeToString())
            AgentProtocol.Type.APPS_NOTICE -> AppsFrame.Notice(p.decodeToString())
            AgentProtocol.Type.APPS_SHAPE -> AppsFrame.Shape(
                window,
                (0 until (p.size - 4) / 8).map { i ->
                    val at = 4 + 8 * i
                    AppsRect(u16(p, at), u16(p, at + 2), u16(p, at + 4), u16(p, at + 6))
                },
            )
            AgentProtocol.Type.APPS_ACTION -> AppsFrame.Action(window, p[4].toInt() and 0xFF)
            AgentProtocol.Type.APPS_READY -> AppsFrame.Ready(p[0].toInt() and 0xFF, p[1].toInt() and 0xFF)
            AgentProtocol.Type.APPS_CLIP_OFFER -> AppsFrame.ClipOffer(
                kinds = if (p.isEmpty()) 0 else p[0].toInt() and 0xFF,
                id = if (p.size >= 9) u32(p, 1) else 0,
                total = if (p.size >= 9) u32(p, 5) else 0,
            )
            AgentProtocol.Type.APPS_CLIP_GET ->
                if (p.size >= 9) AppsFrame.ClipGet(p[0].toInt() and 0xFF, u32(p, 1), u32(p, 5)) else AppsFrame.ClipGet()
            AgentProtocol.Type.APPS_CLIP_DATA ->
                AppsFrame.ClipData(u32(p, 0), u32(p, 4), u32(p, 8), p.copyOfRange(12, p.size))
            AgentProtocol.Type.APPS_CLIP_TEXT -> AppsFrame.ClipText(p.decodeToString())
            AgentProtocol.Type.APPS_SCREEN -> AppsFrame.Screen(window, u16(p, 4), u16(p, 6), u16(p, 8))
            AgentProtocol.Type.APPS_HIDE -> AppsFrame.Hide(
                u16(p, 0), u16(p, 2),
                shown = p[4].toInt() and HIDE_SHOWN != 0,
                apps = p.copyOfRange(5, p.size).decodeToString().split('\n').filter { it.isNotBlank() },
            )
            AgentProtocol.Type.APPS_SHOWN -> AppsFrame.Shown(p[0].toInt() != 0)
            else -> throw AgentProtocolException("Not a remote apps frame: ${type.name}")
        }
    }

    internal fun payload(f: AppsFrame): ByteArray = when (f) {
        is AppsFrame.Hello -> {
            val head = if (f.version >= 2) {
                val flags = (if (f.hover) HELLO_HOVER else 0) or (if (f.clipboard) HELLO_CLIPBOARD else 0) or
                    (if (f.clipManual) HELLO_CLIP_MANUAL else 0) or
                    (if (f.drop) HELLO_DROP else 0)
                byteArrayOf(f.version.toByte(), f.quality.toByte(), flags.toByte())
            } else {
                byteArrayOf(f.version.toByte(), f.quality.toByte())
            }
            head + f.apps.joinToString("\n").encodeToByteArray()
        }
        is AppsFrame.Catalog -> f.json.copyOf()
        is AppsFrame.Window -> {
            val id = f.appId.encodeToByteArray()
            val title = f.title.encodeToByteArray()
            ByteArray(11 + id.size + title.size).also {
                putU32(it, 0, f.window)
                putU32(it, 4, f.parent)
                it[8] = f.flags.toByte()
                putU16(it, 9, id.size)
                id.copyInto(it, 11)
                title.copyInto(it, 11 + id.size)
            }
        }
        is AppsFrame.WindowGone -> window(f.window)
        is AppsFrame.Size -> ByteArray(if (f.scale > 0) 18 else 16).also {
            putU32(it, 0, f.window)
            listOf(f.width, f.height, f.contentX, f.contentY, f.contentW, f.contentH)
                .forEachIndexed { i, v -> putU16(it, 4 + 2 * i, v) }
            if (f.scale > 0) putU16(it, 16, f.scale)
        }
        is AppsFrame.Tile -> {
            val tile = AgentProtocol.encode(f.tile)
            // The SCREEN_TILE payload, without its own 5-byte header.
            window(f.window) + tile.copyOfRange(5, tile.size)
        }
        is AppsFrame.FrameEnd -> ByteArray(8).also { putU32(it, 0, f.window); putU32(it, 4, f.seq) }
        is AppsFrame.Ack -> ByteArray(8).also { putU32(it, 0, f.window); putU32(it, 4, f.seq) }
        is AppsFrame.Pointer -> ByteArray(8).also { putU32(it, 0, f.window); putU16(it, 4, f.x); putU16(it, 6, f.y) }
        is AppsFrame.Focus -> window(f.window)
        is AppsFrame.Close -> window(f.window)
        is AppsFrame.Resize -> ByteArray(8).also {
            putU32(it, 0, f.window); putU16(it, 4, f.width); putU16(it, 6, f.height)
        }
        is AppsFrame.Action -> window(f.window) + f.action.toByte()
        is AppsFrame.Ready -> byteArrayOf(f.version.toByte(), f.flags.toByte())
        is AppsFrame.ClipOffer -> when {
            f.kinds == 0 -> ByteArray(0)
            f.total == 0L -> byteArrayOf(f.kinds.toByte())
            else -> ByteArray(9).also { it[0] = f.kinds.toByte(); putU32(it, 1, f.id); putU32(it, 5, f.total) }
        }
        is AppsFrame.ClipGet ->
            if (f.kind == 0) ByteArray(0)
            else ByteArray(9).also { it[0] = f.kind.toByte(); putU32(it, 1, f.id); putU32(it, 5, f.from) }
        is AppsFrame.ClipData -> ByteArray(12 + f.bytes.size).also {
            putU32(it, 0, f.id); putU32(it, 4, f.total); putU32(it, 8, f.from)
            f.bytes.copyInto(it, 12)
        }
        is AppsFrame.ClipText -> f.text.encodeToByteArray()
        is AppsFrame.Screen -> ByteArray(10).also {
            putU32(it, 0, f.window); putU16(it, 4, f.width); putU16(it, 6, f.height); putU16(it, 8, f.scale)
        }
        is AppsFrame.Hide -> ByteArray(5).also {
            putU16(it, 0, f.width); putU16(it, 2, f.height)
            it[4] = (if (f.shown) HIDE_SHOWN else 0).toByte()
        } + f.apps.joinToString("\n").encodeToByteArray()
        is AppsFrame.Shown -> byteArrayOf(if (f.shown) 1 else 0)
        is AppsFrame.Launch -> f.appId.encodeToByteArray()
        is AppsFrame.Notice -> f.text.encodeToByteArray()
        is AppsFrame.Shape -> ByteArray(4 + 8 * f.rects.size).also {
            putU32(it, 0, f.window)
            f.rects.forEachIndexed { i, r ->
                val at = 4 + 8 * i
                putU16(it, at, r.x); putU16(it, at + 2, r.y); putU16(it, at + 4, r.width); putU16(it, at + 6, r.height)
            }
        }
    }

    private fun window(w: Long) = ByteArray(4).also { putU32(it, 0, w) }

    private fun u16(b: ByteArray, at: Int): Int = ((b[at].toInt() and 0xFF) shl 8) or (b[at + 1].toInt() and 0xFF)

    private fun u32(b: ByteArray, at: Int): Long =
        ((b[at].toLong() and 0xFF) shl 24) or ((b[at + 1].toLong() and 0xFF) shl 16) or
            ((b[at + 2].toLong() and 0xFF) shl 8) or (b[at + 3].toLong() and 0xFF)

    private fun putU16(b: ByteArray, at: Int, v: Int) {
        require(v in 0..0xFFFF) { "u16 out of range: $v" }
        b[at] = (v ushr 8).toByte()
        b[at + 1] = v.toByte()
    }

    private fun putU32(b: ByteArray, at: Int, v: Long) {
        b[at] = (v ushr 24).toByte()
        b[at + 1] = (v ushr 16).toByte()
        b[at + 2] = (v ushr 8).toByte()
        b[at + 3] = v.toByte()
    }
}

/** A rectangle of a remote window's frame, in pixels. */
data class AppsRect(val x: Int, val y: Int, val width: Int, val height: Int)

/** The remote apps frames (see [AppsCodec]); windows are the agent's numbers for this connection. */
sealed interface AppsFrame : AgentFrame {
    /**
     * Client → agent, first frame: the protocol [version], the JPEG [quality] (as `SCREEN_HELLO`), the
     * published [apps] and (version 2 on) whether the host's pointer follows a plain [hover] and
     * whether the clipboards are one, in [clipManual] only for what the user picks. Sent again to change them.
     */
    data class Hello(
        val version: Int,
        val quality: Int,
        val apps: List<String>,
        val hover: Boolean = false,
        val clipboard: Boolean = false,
        val clipManual: Boolean = false,
        val drop: Boolean = false,
    ) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_HELLO
    }

    /** Agent → client: the host's apps as JSON; empty from the client asks for it. */
    class Catalog(val json: ByteArray = ByteArray(0)) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_CATALOG
        override fun equals(other: Any?) = other is Catalog && json.contentEquals(other.json)
        override fun hashCode() = json.contentHashCode()
    }

    /** Agent → client: [window] appeared or changed. [parent] 0 is none; [flags] are `AppsCodec.WINDOW_*`. */
    data class Window(val window: Long, val parent: Long, val flags: Int, val appId: String, val title: String) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_WINDOW
    }

    /** Agent → client: [window] closed. */
    data class WindowGone(val window: Long) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_WINDOW_GONE
    }

    /**
     * Agent → client: [window]'s frame is [width]×[height] and its client area
     * the content rectangle inside it; the rest is the host's decoration or
     * popups. [scale] is its pixels per logical pixel of the host, in 120ths
     * (0 when the agent does not tell). A whole frame follows.
     */
    data class Size(
        val window: Long,
        val width: Int,
        val height: Int,
        val contentX: Int,
        val contentY: Int,
        val contentW: Int,
        val contentH: Int,
        val scale: Int = 0,
    ) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_SIZE
    }

    /** Agent → client: one rectangle of [window]'s next frame. */
    data class Tile(val window: Long, val tile: AgentFrame.ScreenTile) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_TILE
    }

    /** Agent → client: [window]'s frame [seq] is complete. */
    data class FrameEnd(val window: Long, val seq: Long) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_FRAME_END
    }

    /** Client → agent: [window]'s frame [seq] was shown. */
    data class Ack(val window: Long, val seq: Long) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_ACK
    }

    /** Client → agent: the pointer is over ([x], [y]) of [window]'s frame; buttons and wheel act there. */
    data class Pointer(val window: Long, val x: Int, val y: Int) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_POINTER
    }

    /** Client → agent: activate [window]; keys go to it. */
    data class Focus(val window: Long) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_FOCUS
    }

    /** Client → agent: close [window], as its close button would. */
    data class Close(val window: Long) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_CLOSE
    }

    /** Client → agent: resize [window]'s client area, in pixels of its frame. */
    data class Resize(val window: Long, val width: Int, val height: Int) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_RESIZE
    }

    /** Client → agent: start published app [appId]. */
    data class Launch(val appId: String) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_LAUNCH
    }

    /** Agent → client: `<code> <message>`, something the user should know (a launch that failed). */
    data class Notice(val text: String) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_NOTICE
    }

    /** Agent → client: the opaque parts of [window]'s frame outside its client area (popups); sent when they change. */
    data class Shape(val window: Long, val rects: List<AppsRect>) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_SHAPE
    }

    /**
     * Agent → client (version 3 on): what the client's use of the app just did to [window] on the host
     * (its own title bar dragged, its maximize button…), one of `AppsCodec.ACTION_*`, for the client to do
     * to its own window.
     */
    data class Action(val window: Long, val action: Int) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_ACTION
    }

    /**
     * Agent → client (version 4 on): the answer to [Hello]. Only an agent that
     * sends it understands the frames below; [flags] are `AppsCodec.READY_*`.
     */
    data class Ready(val version: Int, val flags: Int) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_READY
    }

    /**
     * Client → agent: something new was copied on the client; the host's clipboard is it from now on.
     * [kinds] are `AppsCodec.CLIP_*` bits, 0 (text) for an agent before version 6. Agent → client
     * (version 6 on): the image [id] of [total] bytes was copied in a published app; with
     * [AppsCodec.HELLO_CLIP_MANUAL], the text or image ([kinds], one bit) too.
     */
    data class ClipOffer(val kinds: Int = 0, val id: Long = 0, val total: Long = 0) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_CLIP_OFFER
    }

    /**
     * Whoever pastes asks for the content: the client's text (a [kind] of 0), or the piece of the image
     * [id] that starts at [from] (version 6 on), once the one before is here. The [id] is the offer's for
     * an image of the host, and the agent's own, new in each paste, for one of the client.
     */
    data class ClipGet(val kind: Int = 0, val id: Long = 0, val from: Long = 0) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_CLIP_GET
    }

    /** Client → agent, the answer to [ClipGet], empty for none; agent → client, what was copied in a published app. */
    class ClipText(val text: String) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_CLIP_TEXT
        override fun equals(other: Any?) = other is ClipText && text == other.text
        override fun hashCode() = text.hashCode()

        // Never the text: it may be a password, and this ends up in logs.
        override fun toString() = "ClipText(${text.length} chars)"
    }

    /** The answer to [ClipGet] of an image, a PNG of [total] bytes (or of a host's text offered, its UTF-8): those [from] there on. A [total] of 0: there is none. */
    class ClipData(val id: Long, val total: Long, val from: Long, val bytes: ByteArray) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_CLIP_DATA
        override fun equals(other: Any?) =
            other is ClipData && id == other.id && total == other.total && from == other.from && bytes.contentEquals(other.bytes)
        override fun hashCode() = 31 * id.hashCode() + from.hashCode()

        // Never the image, as with the text.
        override fun toString() = "ClipData(id=$id, total=$total, from=$from, ${bytes.size} bytes)"
    }

    /**
     * Client → agent: show [window] on a screen of its own that nobody sees, its
     * client area of [width]×[height] logical pixels drawn at [scale] 120ths
     * (ADR-0036). A [width] of 0 puts it back where it was.
     */
    data class Screen(val window: Long, val width: Int, val height: Int, val scale: Int) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_SCREEN
    }

    /**
     * Client → agent (version 5 on): keep the windows of [apps], and of no other,
     * off the host's monitors, on a screen nobody sees of at least
     * [width]×[height] pixels (ADR-0037). [shown] if the host's key had them on
     * the monitors before this connection: they stay until it is pressed again.
     */
    data class Hide(val width: Int, val height: Int, val shown: Boolean, val apps: List<String>) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_HIDE
    }

    /** Agent → client: the host's key brought the hidden windows to the monitors ([shown]) or hid them again. */
    data class Shown(val shown: Boolean) : AppsFrame {
        override val type get() = AgentProtocol.Type.APPS_SHOWN
    }
}
