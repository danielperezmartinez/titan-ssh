package io.github.danielperezmartinez.titanssh.ui

import io.github.danielperezmartinez.titanssh.terminal.RemoteClipboard
import io.github.danielperezmartinez.titanssh.terminal.MousepadTyping
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import io.github.danielperezmartinez.titanssh.theme.TitanColors
import io.github.danielperezmartinez.titanssh.theme.TitanTheme
import androidx.compose.ui.Alignment
import kotlinx.coroutines.launch
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.awt.awtEventOrNull
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.painter.BitmapPainter
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.graphics.toComposeImageBitmap
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEvent
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.isPrimaryPressed
import androidx.compose.ui.input.pointer.isSecondaryPressed
import androidx.compose.ui.input.pointer.isTertiaryPressed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.loadSvgPainter
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Window
import androidx.compose.ui.window.WindowDecoration
import androidx.compose.ui.window.WindowPosition
import androidx.compose.ui.window.rememberWindowState
import io.github.danielperezmartinez.titanssh.terminal.AgentFrame
import io.github.danielperezmartinez.titanssh.terminal.AppsCodec
import io.github.danielperezmartinez.titanssh.terminal.AppsFrame
import io.github.danielperezmartinez.titanssh.terminal.AppsRect
import io.github.danielperezmartinez.titanssh.terminal.InputKeys
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppWindow
import io.github.danielperezmartinez.titanssh.terminal.RemoteApps
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppsHub
import io.github.danielperezmartinez.titanssh.terminal.RemoteCatalogApp
import io.github.danielperezmartinez.titanssh.terminal.RemotePointer
import io.github.danielperezmartinez.titanssh.terminal.TabPhase
import io.github.danielperezmartinez.titanssh.terminal.drawScreenSurface
import io.github.danielperezmartinez.titanssh.terminal.toggleHiddenOnHost
import java.awt.Component
import java.awt.Cursor
import java.awt.Point
import java.awt.RenderingHints
import java.awt.Toolkit
import java.awt.event.MouseEvent
import java.awt.image.BufferedImage
import java.io.ByteArrayInputStream
import java.util.Base64
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import org.jetbrains.skia.Image

/**
 * The windows of every open remote apps tab (ADR-0034), each a window of the
 * desktop app with the remote app's title and icon: it shows the remote
 * window's client area one remote pixel per screen pixel, and its mouse and
 * keyboard go to that window. The host's decoration is left out; this
 * window's own takes its place, and closing it asks the app to close. An app
 * that draws its own title bar gets a window without a frame, and that bar
 * moves, minimizes and maximizes it ([WindowMover]). The
 * menus that stick out of a remote window show as borderless windows beside
 * it. Call it inside the desktop app's `application`.
 */
@Composable
fun RemoteAppWindows() {
    val tabs by RemoteAppsHub.tabs.collectAsState()
    for (tab in tabs) {
        val apps = tab.remoteApps ?: continue
        key(tab.id) {
            val status by tab.status.collectAsState()
            val published by tab.publishedApps.collectAsState()
            RemoteAppWindows(
                apps,
                live = status.phase == TabPhase.CONNECTED,
                send = tab::sendInput,
                hidden = published.filter { it.hidden }.map { it.id },
                onToggleHidden = tab::toggleHiddenOnHost,
            )
        }
    }
}

/**
 * The windows of [apps], whose input goes out through [send]; [live] while
 * connected. The host keeps those of the [hidden] apps off its monitors
 * (ADR-0037); [onToggleHidden] changes it for the app of a window, by its app id.
 */
@Composable
fun RemoteAppWindows(
    apps: RemoteApps,
    live: Boolean,
    send: (AgentFrame) -> Unit,
    hidden: List<String> = emptyList(),
    onToggleHidden: (String) -> Unit = {},
) {
    val ready by apps.ready.collectAsState()
    val shownOnHost by apps.shownOnHost.collectAsState()
    LaunchedEffect(ready, hidden, shownOnHost) {
        if ((ready?.version ?: 0) < AppsCodec.HIDE_VERSION) return@LaunchedEffect
        val (w, h) = largestScreen()
        send(AppsFrame.Hide(w, h, shownOnHost, hidden))
    }
    val windows by apps.windows.collectAsState()
    val catalog by apps.catalog.collectAsState()
    val icons = remember(catalog) { HashMap<String, Painter?>() }
    val remotePointer by apps.cursor.collectAsState()
    val pointer = remember(remotePointer) { awtCursor(remotePointer) }
    for (w in windows) {
        if (w.surface == null || w.content.width <= 0 || w.content.height <= 0) continue
        // AWT cannot give a frame to, or take it from, a window on screen: it opens again.
        key(w.key, w.bare) {
            val icon = icons.getOrPut(w.appId) { iconFor(catalog, w.appId) }
            RemoteWindow(send, apps, w.key, icon, live, pointer, onToggleHidden)
        }
    }
    apps.clipboard?.let { clip ->
        val open by clip.panelOpen.collectAsState()
        if (open) ClipboardPanelWindow(clip, send)
    }
}

/**
 * [clip]'s panel as a small window of its own above the remote ones, as they may be small;
 * "Enviar y pegar" pastes in the remote window that had the focus last.
 */
@Composable
private fun ClipboardPanelWindow(clip: RemoteClipboard, send: (AgentFrame) -> Unit) {
    val scope = rememberCoroutineScope()
    val keys = remember { ClipboardKeys() }
    val state = rememberWindowState(position = WindowPosition.Aligned(Alignment.Center), size = DpSize(420.dp, 580.dp))
    val sendAndPaste = { scope.launch { sendAndPaste(clip, send) }; Unit }
    Window(
        onCloseRequest = { clip.showPanel(false) },
        state = state,
        title = "Portapapeles",
        alwaysOnTop = true,
        onPreviewKeyEvent = { event ->
            if (event.key == Key.Escape && event.type == KeyEventType.KeyDown) {
                clip.showPanel(false)
                return@Window true
            }
            keys.takes(event, onPanel = { clip.showPanel(false) }, onSendAndPaste = sendAndPaste)
        },
    ) {
        TitanTheme {
            Box(Modifier.fillMaxSize().background(TitanColors.Canvas).verticalScroll(rememberScrollState())) {
                ClipboardPanel(clip, onClose = { clip.showPanel(false) }, onSendAndPaste = sendAndPaste, modifier = Modifier.fillMaxWidth())
            }
        }
    }
}



@OptIn(ExperimentalComposeUiApi::class)
@Composable
private fun RemoteWindow(
    sendInput: (AgentFrame) -> Unit,
    apps: RemoteApps,
    key: Long,
    icon: Painter?,
    live: Boolean,
    pointer: Cursor,
    onToggleHidden: (String) -> Unit,
) {
    val windows by apps.windows.collectAsState()
    val w = windows.firstOrNull { it.key == key } ?: return
    val current by rememberUpdatedState(w)
    // The remote window's number in this connection, read when sending.
    fun number(): Long? = apps.numberOf(key)
    fun send(make: (Long) -> AgentFrame) {
        number()?.let { sendInput(make(it)) }
    }

    val density0 = remember { java.awt.GraphicsEnvironment.getLocalGraphicsEnvironment().defaultScreenDevice.defaultConfiguration.defaultTransform.scaleX.toFloat() }
    val state = rememberWindowState(
        position = WindowPosition.PlatformDefault,
        size = SizeClaim.within(
            DpSize((w.content.width / density0).dp, (w.content.height / density0).dp),
            remember { freeArea(java.awt.GraphicsEnvironment.getLocalGraphicsEnvironment().defaultScreenDevice.defaultConfiguration).size },
        ),
    )
    val claim = remember { SizeClaim() }
    // The user is at this window: its size counts, not that of another computer that shows it too.
    fun used() {
        val size = claim.used() ?: return
        send { AppsFrame.Resize(it, size.width.coerceIn(1, 0xFFFF), size.height.coerceIn(1, 0xFFFF)) }
    }
    val typing = remember { HardwareTyping() }
    val hideKey = remember { HideKey() }
    val clipKeys = remember { ClipboardKeys() }
    val scope = rememberCoroutineScope()
    val title = w.title + if (w.stale || !live) "  (reconectando)" else ""
    Window(
        onCloseRequest = { send { AppsFrame.Close(it) } },
        state = state,
        title = title,
        icon = icon,
        decoration = if (w.bare) WindowDecoration.Undecorated(BARE_RESIZE_BORDER) else WindowDecoration.SystemDefault,
        onPreviewKeyEvent = { event ->
            if (hideKey.takes(event) { onToggleHidden(current.appId) }) return@Window true
            apps.clipboard?.let { clip ->
                if (clipKeys.takes(event, onPanel = { clip.showPanel() }, onSendAndPaste = { scope.launch { sendAndPaste(clip, sendInput) } })) {
                    return@Window true
                }
            }
            val frames = typing.frames(event) ?: return@Window false
            used()
            frames.forEach(sendInput)
            true
        },
    ) {
        val awt = window
        val mover = remember { WindowMover(awt, bare = w.bare) }
        val shownPointer = remember { ShownPointer() }
        shownPointer.Follow(pointer)
        LaunchedEffect(Unit) {
            apps.actions.collect { (window, action) ->
                if (window != key) return@collect
                when (action) {
                    AppsCodec.ACTION_MOVE -> mover.startMove()
                    AppsCodec.ACTION_MINIMIZE -> mover.minimize()
                    AppsCodec.ACTION_MAXIMIZE -> mover.maximize()
                    AppsCodec.ACTION_RESTORE -> mover.restore()
                }
            }
        }
        val focused = LocalWindowInfo.current.isWindowFocused
        LaunchedEffect(focused) {
            if (focused) {
                send { AppsFrame.Focus(it) }
                used()
            }
        }
        DisposableEffect(focused) {
            apps.clipboard?.focus(key, focused)
            onDispose { apps.clipboard?.focus(key, false) }
        }
        // The size of this window's client area, in pixels.
        var view by remember { mutableStateOf(IntSize.Zero) }
        // The size this window took on its own (the remote one's), and when the user's last resize went out.
        var expected by remember { mutableStateOf<IntSize?>(null) }
        var lastSent by remember { mutableStateOf(0L) }
        val scale = awt.graphicsConfiguration.defaultTransform.scaleX.toFloat()

        // The remote window has a new size (or this one its first layout): take it,
        // unless it is the answer to the user's resize still on its way.
        LaunchedEffect(w.content.width, w.content.height, view != IntSize.Zero) {
            val target = IntSize(w.content.width, w.content.height)
            claim.remote(target)
            if (view == IntSize.Zero) return@LaunchedEffect
            if (view == target) {
                expected = target
                return@LaunchedEffect
            }
            if (mover.maximized) {
                // This window fills its screen, not the host's: the remote one takes its
                // size, unless another computer changed it (then, once this one is used).
                if (!claim.inUse) {
                    expected = view
                    return@LaunchedEffect
                }
                delay(RESIZE_SETTLE_MILLIS * 2)
                expected = view
                send { AppsFrame.Resize(it, view.width.coerceIn(1, 0xFFFF), view.height.coerceIn(1, 0xFFFF)) }
                return@LaunchedEffect
            }
            if (System.currentTimeMillis() - lastSent < RESIZE_SETTLE_MILLIS * 4) return@LaunchedEffect
            val extraW = state.size.width.value - view.width / scale
            val extraH = state.size.height.value - view.height / scale
            val whole = DpSize((target.width / scale + extraW).dp, (target.height / scale + extraH).dp)
            val fit = SizeClaim.within(whole, freeArea(awt.graphicsConfiguration).size)
            expected = IntSize(
                if (fit.width == whole.width) target.width else ((fit.width.value - extraW) * scale).roundToInt(),
                if (fit.height == whole.height) target.height else ((fit.height.value - extraH) * scale).roundToInt(),
            )
            state.size = fit
        }
        // The user resized this window: the remote one follows once the drag rests.
        LaunchedEffect(view) {
            if (view == IntSize.Zero || expected == null || view == expected) return@LaunchedEffect
            delay(RESIZE_SETTLE_MILLIS)
            lastSent = System.currentTimeMillis()
            send { AppsFrame.Resize(it, view.width.coerceIn(1, 0xFFFF), view.height.coerceIn(1, 0xFFFF)) }
        }

        val drop = apps.drop
        val dragScope = rememberCoroutineScope()
        val dragOut = remember(drop) { drop?.let { DesktopDragOut(it, dragScope) } }
        Box(
            Modifier.fillMaxSize().background(Color.Black).onSizeChanged {
                view = it
                claim.shown(it)
            }
                .acceptDrops(enabled = { drop?.enabled == true && !current.stale && live }) { x, y, items ->
                    val n = number() ?: return@acceptDrops false
                    drop?.drop(n, current.content.x + x, current.content.y + y, items) == true
                },
        ) {
            Canvas(
                Modifier.fillMaxSize().pointerInput(key) {
                    remoteMouse(current = { current.content.x to current.content.y }, shownPointer, mover, onLeave = dragOut?.let { it::left }) { frame ->
                        if (frame is MouseOut.Input) used()
                        sendWith(frame, ::send, sendInput)
                    }
                },
            ) {
                val s = current.surface ?: return@Canvas
                val c = current.content
                // Repaints on each frame.
                current.frame
                clipRect(0f, 0f, c.width.toFloat(), c.height.toFloat()) {
                    drawScreenSurface(
                        s, -c.x.toFloat(), -c.y.toFloat(), 1f,
                        alpha = if (current.stale || !live) 0.6f else 1f,
                        filterQuality = FilterQuality.None,
                    )
                }
            }
            if (drop != null) DropProgressBar(drop, Modifier.align(androidx.compose.ui.Alignment.BottomStart))
        }

        // The menus that stick out of the remote window, beside this one.
        if (w.shape.isNotEmpty() && !w.stale) {
            val origin = runCatching { awt.contentPane.locationOnScreen }.getOrNull()
            if (origin != null) {
                for (rect in w.shape) {
                    key(rect) { PopupWindow(sendInput, apps, key, rect, origin.x, origin.y, scale, pointer, ::send) }
                }
            }
        }
    }
}

/**
 * Ctrl+Alt+Shift+H, which the host has as its own key for the same: it shows or
 * hides the app on the host's monitors, and nothing of it reaches the app.
 */
internal class HideKey {
    // Until another key goes down, what the platform types is this one's.
    private var held = false

    fun takes(event: KeyEvent, action: () -> Unit): Boolean {
        if (event.type == KeyEventType.KeyDown) {
            val pressed = event.key == Key.H && event.isCtrlPressed && event.isAltPressed && event.isShiftPressed
            // It repeats while held.
            if (pressed && !held) action()
            held = pressed
            return pressed
        }
        val mine = held
        if (event.type == KeyEventType.KeyUp && event.key == Key.H) held = false
        return mine
    }
}

/** The size of this computer's largest screen, in pixels: no remote window needs more to be whole. */
private fun largestScreen(): Pair<Int, Int> {
    val modes = runCatching {
        java.awt.GraphicsEnvironment.getLocalGraphicsEnvironment().screenDevices.map { it.displayMode }
    }.getOrDefault(emptyList())
    val w = modes.maxOfOrNull { it.width } ?: 0
    val h = modes.maxOfOrNull { it.height } ?: 0
    return w.coerceIn(MIN_HIDDEN_WIDTH, 0x4000) to h.coerceIn(MIN_HIDDEN_HEIGHT, 0x4000)
}

private const val MIN_HIDDEN_WIDTH = 1280
private const val MIN_HIDDEN_HEIGHT = 800

/** One popup of window [key]: frame rectangle [rect], placed against the content's screen origin. */
@Composable
private fun PopupWindow(
    sendInput: (AgentFrame) -> Unit,
    apps: RemoteApps,
    key: Long,
    rect: AppsRect,
    originX: Int,
    originY: Int,
    scale: Float,
    pointer: Cursor,
    send: ((Long) -> AgentFrame) -> Unit,
) {
    val windows by apps.windows.collectAsState()
    val w = windows.firstOrNull { it.key == key } ?: return
    val current by rememberUpdatedState(w)
    val x = originX + (rect.x - w.content.x) / scale
    val y = originY + (rect.y - w.content.y) / scale
    val state = rememberWindowState(
        position = WindowPosition(x.dp, y.dp),
        size = DpSize((rect.width / scale).dp, (rect.height / scale).dp),
    )
    Window(
        onCloseRequest = {},
        state = state,
        title = "",
        // Opaque: the rectangle is the popup's own, and a transparent window
        // shows nothing on some Linux desktops.
        undecorated = true,
        resizable = false,
        focusable = false,
        alwaysOnTop = true,
    ) {
        val shownPointer = remember { ShownPointer() }
        shownPointer.Follow(pointer)
        Canvas(
            Modifier.fillMaxSize().pointerInput(rect) {
                remoteMouse(current = { rect.x to rect.y }, shownPointer) { frame -> sendWith(frame, send, sendInput) }
            },
        ) {
            val s = current.surface ?: return@Canvas
            current.frame
            clipRect(0f, 0f, rect.width.toFloat(), rect.height.toFloat()) {
                drawScreenSurface(s, -rect.x.toFloat(), -rect.y.toFloat(), 1f, filterQuality = FilterQuality.None)
            }
        }
    }
}

/** What [remoteMouse] produces: a point of the frame, or an input frame. */
private sealed interface MouseOut {
    data class At(val x: Int, val y: Int) : MouseOut
    data class Input(val frame: AgentFrame) : MouseOut
}

private fun sendWith(out: MouseOut, send: ((Long) -> AgentFrame) -> Unit, sendInput: (AgentFrame) -> Unit) {
    when (out) {
        is MouseOut.At -> send { AppsFrame.Pointer(it, out.x.coerceIn(0, 0xFFFF), out.y.coerceIn(0, 0xFFFF)) }
        is MouseOut.Input -> sendInput(out.frame)
    }
}

/**
 * A mouse over a remote window's pixels drawn at ([current]) of its frame:
 * each move says where the pointer is (the agent moves the host's pointer
 * only to click, drag or scroll), and buttons and wheel go as they are. While
 * [mover] moves the window the moves are its own, and only the release goes.
 */
@OptIn(ExperimentalComposeUiApi::class)
private suspend fun androidx.compose.ui.input.pointer.PointerInputScope.remoteMouse(
    current: () -> Pair<Int, Int>,
    pointer: ShownPointer,
    mover: WindowMover? = null,
    onLeave: ((MouseEvent) -> Unit)? = null,
    out: (MouseOut) -> Unit,
) = awaitPointerEventScope {
    var buttons = 0
    var leftWhilePressed = false
    var lastX = -1
    var lastY = -1
    while (true) {
        val event = awaitPointerEvent()
        val change = event.changes.firstOrNull() ?: continue
        if (event.type == PointerEventType.Exit) {
            pointer.left()
            continue
        }
        event.awtEventOrNull?.component?.let(pointer::over)
        if (mover?.moving == true) mover.follow()
        // Dragging out of the window: what the host's app drags may come here (ADR-0039).
        val outside = change.position.x < 0 || change.position.y < 0 || change.position.x >= size.width || change.position.y >= size.height
        if (buttons and 1 != 0 && event.buttons.isPrimaryPressed && outside && !leftWhilePressed && mover?.moving != true) {
            leftWhilePressed = true
            (event.awtEventOrNull as? MouseEvent)?.let { onLeave?.invoke(it) }
        }
        if (!event.buttons.isPrimaryPressed) leftWhilePressed = false
        val (ox, oy) = current()
        val x = ox + change.position.x.roundToInt()
        val y = oy + change.position.y.roundToInt()
        if ((x != lastX || y != lastY) && mover?.moving != true) {
            out(MouseOut.At(x, y))
            lastX = x
            lastY = y
        }
        if (event.type == PointerEventType.Scroll) {
            val d = change.scrollDelta
            val dx = (d.x * WHEEL_NOTCH).roundToInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
            val dy = (-d.y * WHEEL_NOTCH).roundToInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
            if (dx != 0 || dy != 0) out(MouseOut.Input(AgentFrame.Scroll(dx, dy)))
            change.consume()
            continue
        }
        val now = (if (event.buttons.isPrimaryPressed) 1 else 0) or
            (if (event.buttons.isSecondaryPressed) 2 else 0) or
            (if (event.buttons.isTertiaryPressed) 4 else 0)
        if ((now xor buttons) and 1 != 0) {
            if (now and 1 != 0) (event.awtEventOrNull as? MouseEvent)?.let { mover?.press(it.locationOnScreen) } else mover?.release()
        }
        for ((bit, button) in BUTTONS) {
            if ((now xor buttons) and bit != 0) out(MouseOut.Input(AgentFrame.PointerButton(button, pressed = now and bit != 0)))
        }
        buttons = now
        event.changes.forEach { it.consume() }
    }
}

/** The icon the destination's catalog has for windows of [appId]; null when none or unreadable. */
private fun iconFor(catalog: List<RemoteCatalogApp>?, appId: String): Painter? {
    val app = catalog?.firstOrNull { it.id.equals(appId, true) || it.wmClass?.equals(appId, true) == true } ?: return null
    val data = app.icon?.let { runCatching { Base64.getDecoder().decode(it) }.getOrNull() } ?: return null
    return runCatching {
        when (app.iconType) {
            "svg" -> loadSvgPainter(ByteArrayInputStream(data), Density(1f))
            else -> BitmapPainter(Image.makeFromEncoded(data).toComposeImageBitmap())
        }
    }.getOrNull()
}

/**
 * The remote pointer's shape over one of these windows, put on its AWT
 * component directly: `pointerHoverIcon` takes any two custom cursors for the
 * same one and would keep the first.
 */
private class ShownPointer {
    private var cursor: Cursor = Cursor.getDefaultCursor()
    private var component: Component? = null

    /** Shows [pointer] from now on, at once if the mouse is over the window. */
    @Composable
    fun Follow(pointer: Cursor) {
        LaunchedEffect(pointer) {
            cursor = pointer
            component?.cursor = pointer
        }
    }

    /** The mouse is over [on]: Compose sets its own cursor there when it comes from a resize border. */
    fun over(on: Component) {
        component = on
        if (on.cursor !== cursor) on.cursor = cursor
    }

    /** The mouse left for a border or another window. */
    fun left() {
        component = null
    }
}

/** The border of a window without a frame that resizes it. */
private val BARE_RESIZE_BORDER = 5.dp

/** A wheel notch in the protocol's units. */
private const val WHEEL_NOTCH = 120f

/** How long a resize of this window rests before the remote window follows. */
private const val RESIZE_SETTLE_MILLIS = 250L

private val BUTTONS = listOf(
    1 to InputKeys.BUTTON_LEFT,
    2 to InputKeys.BUTTON_RIGHT,
    4 to InputKeys.BUTTON_MIDDLE,
)

/**
 * [p] as an AWT cursor, the default arrow until the destination sent one. The
 * image keeps its pixels (the windows are drawn at scale 1 too) on a canvas of
 * the size the system wants, and shrinks only if it does not fit.
 */
private fun awtCursor(p: RemotePointer?): Cursor {
    if (p == null) return Cursor.getDefaultCursor()
    return runCatching {
        val toolkit = Toolkit.getDefaultToolkit()
        val best = toolkit.getBestCursorSize(p.width, p.height)
        if (best.width <= 0 || best.height <= 0) return Cursor.getDefaultCursor()
        val fit = minOf(1.0, best.width / p.width.toDouble(), best.height / p.height.toDouble())
        val source = BufferedImage(p.width, p.height, BufferedImage.TYPE_INT_ARGB)
        source.setRGB(0, 0, p.width, p.height, p.argb, 0, p.width)
        val image = BufferedImage(best.width, best.height, BufferedImage.TYPE_INT_ARGB)
        val g = image.createGraphics()
        g.setRenderingHint(RenderingHints.KEY_INTERPOLATION, RenderingHints.VALUE_INTERPOLATION_BILINEAR)
        g.drawImage(source, 0, 0, (p.width * fit).roundToInt().coerceAtLeast(1), (p.height * fit).roundToInt().coerceAtLeast(1), null)
        g.dispose()
        val hot = Point((p.hotX * fit).toInt().coerceIn(0, best.width - 1), (p.hotY * fit).toInt().coerceIn(0, best.height - 1))
        toolkit.createCustomCursor(image, hot, "titan-remote-pointer")
    }.getOrElse { Cursor.getDefaultCursor() }
}
