package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEvent
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.key.utf16CodePoint
import androidx.compose.ui.input.pointer.AwaitPointerEventScope
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.PointerInputChange
import androidx.compose.ui.input.pointer.PointerType
import androidx.compose.ui.input.pointer.isAltPressed
import androidx.compose.ui.input.pointer.isCtrlPressed
import androidx.compose.ui.input.pointer.isPrimaryPressed
import androidx.compose.ui.input.pointer.isSecondaryPressed
import androidx.compose.ui.input.pointer.isTertiaryPressed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.danielperezmartinez.titanssh.config.DesktopSettings
import io.github.danielperezmartinez.titanssh.config.MAX_DESKTOP_ZOOM
import io.github.danielperezmartinez.titanssh.terminal.AgentFrame
import io.github.danielperezmartinez.titanssh.terminal.ConnectionQuality
import io.github.danielperezmartinez.titanssh.terminal.InputKeys
import io.github.danielperezmartinez.titanssh.terminal.KeyBarAction
import io.github.danielperezmartinez.titanssh.terminal.KeyBarKey
import io.github.danielperezmartinez.titanssh.terminal.MousepadMotion
import io.github.danielperezmartinez.titanssh.terminal.MousepadStatus
import io.github.danielperezmartinez.titanssh.terminal.MousepadTyping
import io.github.danielperezmartinez.titanssh.terminal.QualityGrade
import io.github.danielperezmartinez.titanssh.terminal.ScreenView
import io.github.danielperezmartinez.titanssh.terminal.ScreenViewport
import io.github.danielperezmartinez.titanssh.terminal.SessionTab
import io.github.danielperezmartinez.titanssh.terminal.TabPhase
import io.github.danielperezmartinez.titanssh.terminal.TabStatus
import io.github.danielperezmartinez.titanssh.terminal.drawScreenSurface
import io.github.danielperezmartinez.titanssh.terminal.isAndroidRuntime
import io.github.danielperezmartinez.titanssh.theme.TitanColors
import io.github.danielperezmartinez.titanssh.theme.TitanDimens
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

/**
 * A mouse pad tab (ADR-0016), or a remote desktop tab (ADR-0029), which is
 * the same with the destination's screen behind the surface: there a mouse
 * points straight at the screen (its position, buttons and wheel), while touch
 * keeps the touchpad gestures below, with the remote cursor drawn on the image
 * and a zoom that follows it.
 *
 * The mouse pad is the phone as the destination's touchpad and keyboard. The
 * surface takes the gestures of a laptop touchpad:
 *
 * - one finger moves the pointer, and a tap is a left click;
 * - two fingers scroll, and a two-finger tap is a right click (three, middle);
 * - holding a finger still presses the left button, to drag until it lifts.
 *
 * Below it, buttons to hold as a mouse's and, on Android, the user's key bar
 * ([KeyBarRow], the same [keyBar] as the terminal's: sticky Ctrl/Alt/Shift/Win
 * and the keys a phone keyboard lacks; its `[*]` calls [onConfigureKeyBar]) and
 * the system keyboard, as [softKeyboard] says. Events go out through [SessionTab.sendInput]; the strip on top says
 * whether they reach the desktop.
 */
@Composable
fun MousepadView(
    tab: SessionTab,
    modifier: Modifier = Modifier,
    keyBar: List<KeyBarKey> = emptyList(),
    onConfigureKeyBar: () -> Unit = {},
    softKeyboard: SoftKeyboardSettings = SoftKeyboardSettings(),
    fullscreen: Boolean = false,
    onFullscreen: (Boolean) -> Unit = {},
    onViewChange: (change: (DesktopSettings) -> DesktopSettings) -> Unit = {},
    savedView: DesktopSettings = tab.resolved.session.desktop,
) {
    val status by tab.status.collectAsState()
    val pad by tab.mousepad.collectAsState()
    val pendingHostKey by tab.pendingHostKey.collectAsState()
    val changedHostKey by tab.changedHostKey.collectAsState()
    val scope = rememberCoroutineScope()
    val motion = remember(tab.id) { MousepadMotion(tab.resolved.session.mousepad) }
    val hardwareTyping = remember(tab.id) { HardwareTyping() }
    // The clipboard shared with a remote desktop (ADR-0038), and its panel.
    val clip = tab.desktopClipboard
    val clipKeys = remember(tab.id) { ClipboardKeys() }
    val clipPanel by (clip?.panelOpen ?: MutableStateFlow(false)).collectAsState()
    val clipNotice by tab.clipNotice.collectAsState()
    val windowFocused = LocalWindowInfo.current.isWindowFocused
    if (clip != null) {
        // In the automatic mode, coming back to the desktop offers what was copied here meanwhile.
        LaunchedEffect(clip, windowFocused) { clip.focus(0, windowFocused) }
        DisposableEffect(clip) { onDispose { clip.focus(0, false) } }
    }
    val density = LocalDensity.current
    val haptics = LocalHapticFeedback.current
    val keyboardController = LocalSoftwareKeyboardController.current
    val clipboard = LocalClipboardManager.current
    val keyboardFocus = remember { FocusRequester() }
    val surfaceFocus = remember { FocusRequester() }

    // Remote desktop only (ADR-0029): the screen, how it fits the surface and
    // whether a mouse hovers it (then its own pointer stands for the cursor).
    val remote = tab.remoteScreen
    // The screen changes with every frame and cursor move: it is read where it
    // is used (drawing, pointer mapping), so they do not recompose the view.
    val noScreen = remember { MutableStateFlow(ScreenView()) }
    val screenView = (remote?.view ?: noScreen).collectAsState()
    var surfaceSize by remember { mutableStateOf(IntSize.Zero) }
    // How the viewer shows the screen, as the session last left it, and where
    // a mouse panned it to (null: the view follows the remote cursor).
    var actualSize by remember(tab.id) { mutableStateOf(savedView.actualSize) }
    var zoom by remember(tab.id) { mutableFloatStateOf(savedView.zoom.coerceIn(1f, MAX_DESKTOP_ZOOM)) }
    var pan by remember(tab.id) { mutableStateOf<Offset?>(null) }
    var mouseAt by remember(tab.id) { mutableStateOf<Offset?>(null) }
    var panelOpen by remember(tab.id) { mutableStateOf(false) }
    var bottomShown by remember(tab.id) { mutableStateOf(false) }
    var minimap by remember(tab.id) { mutableStateOf(savedView.minimap) }
    var barHides by remember(tab.id) { mutableStateOf(savedView.barHides) }
    var barAt by remember(tab.id) { mutableStateOf(Offset(savedView.barX, savedView.barY)) }
    val screenSize by remember { derivedStateOf { screenView.value.surface?.let { IntSize(it.width, it.height) } } }

    fun setView(newActualSize: Boolean, newZoom: Float) {
        actualSize = newActualSize
        zoom = newZoom.coerceIn(1f, MAX_DESKTOP_ZOOM)
        // A new scale starts around the cursor.
        pan = null
        onViewChange { it.copy(actualSize = actualSize, zoom = zoom) }
    }

    fun viewport(view: ScreenView, size: IntSize): ScreenViewport? = view.surface?.let { s ->
        val focus = pan
        ScreenViewport(
            size.width.toFloat(), size.height.toFloat(), s.width, s.height,
            zoom = zoom,
            focusX = focus?.x ?: view.cursorX.toFloat(),
            focusY = focus?.y ?: view.cursorY.toFloat(),
            actualSize = actualSize,
        )
    }
    var hovering by remember { mutableStateOf(false) }
    var surfaceAt by remember { mutableStateOf(Offset.Zero) }

    fun send(frame: AgentFrame) = tab.sendInput(frame)

    val typing = remember(tab.id) { StickyTyping(tab::sendInput) }

    fun click(button: Int) {
        send(AgentFrame.PointerButton(button, pressed = true))
        send(AgentFrame.PointerButton(button, pressed = false))
    }

    // The viewer's controls (remote desktop only): in the desktop's strip and
    // full screen bar, behind [#] vista on a phone.
    val phone = isAndroidRuntime()
    val cropped by remember {
        derivedStateOf { viewport(screenView.value, surfaceSize)?.cropped == true }
    }
    val controls = remote?.let {
        ViewerControls(
            actualSize = actualSize,
            zoom = zoom,
            percent = screenSize?.let { size ->
                val vp = ScreenViewport(
                    surfaceSize.width.toFloat(), surfaceSize.height.toFloat(), size.width, size.height,
                    zoom = zoom, actualSize = actualSize,
                )
                (vp.scale * 100).roundToInt().takeIf { vp.scale > 0f }
            },
            fullscreen = fullscreen,
            minimap = minimap.takeIf { cropped },
            onMinimap = { on ->
                minimap = on
                onViewChange { it.copy(minimap = on) }
            },
            onActualSize = { setView(it, zoom) },
            onZoom = { setView(actualSize, it) },
            onCtrlAltDel = { send(AgentFrame.Key(InputKeys.DELETE, InputKeys.MOD_CTRL or InputKeys.MOD_ALT)) },
            onFullscreen = { on ->
                panelOpen = false
                onFullscreen(on)
            },
        )
    }

    val currentControls by rememberUpdatedState(controls)

    Column(modifier.fillMaxSize().background(TitanColors.TerminalBg).imePadding()) {
        pendingHostKey?.let { pending ->
            HostKeyPromptBar(
                fingerprint = pending.info.fingerprintSha256,
                keyType = pending.info.keyType,
                host = pending.info.host,
                onAccept = { pending.accept() },
                onReject = { pending.reject() },
            )
            Hairline()
        }
        changedHostKey?.let { changed ->
            ChangedHostKeyBar(changed, onReplace = { scope.launch { tab.replaceHostKey() } })
            Hairline()
        }
        var causeOpen by remember(tab.id) { mutableStateOf(false) }
        val cause = status.cause
        val quality = watchedQuality(tab)
        if (!fullscreen) {
            MousepadStatusStrip(
                status,
                quality,
                pad,
                onReconnect = { tab.reconnectNow() },
                causeOpen = causeOpen && cause != null,
                onToggleCause = if (cause != null) ({ causeOpen = !causeOpen }) else null,
                // Desktop: the controls themselves; a phone: [#] vista, which opens them.
                trailing = controls?.let { c ->
                    {
                        if (phone) {
                            Text(
                                "[#] vista · ${c.summary(phone = true)}",
                                style = MaterialTheme.typography.labelSmall,
                                color = TitanColors.Accent,
                                modifier = Modifier
                                    .clickable { panelOpen = !panelOpen }
                                    .padding(horizontal = TitanDimens.SpaceXs, vertical = TitanDimens.SpaceSm),
                            )
                        } else {
                            ViewerStripControls(c, Modifier.padding(horizontal = TitanDimens.SpaceXs))
                        }
                    }
                },
            )
            Hairline()
            if (causeOpen && cause != null) {
                StatusDetailPanel(cause)
                Hairline()
            }
        }

        Box(Modifier.weight(1f).fillMaxWidth()) {
            Box(
                Modifier
                    .fillMaxSize()
                    // A zoomed remote screen draws past the surface: keep it inside.
                    .clipToBounds()
                    .focusRequester(surfaceFocus)
                    .focusable()
                    .onPreviewKeyEvent { event ->
                        // Ctrl+Alt+Intro is the viewer's: full screen in and out.
                        if (remote != null && event.isCtrlPressed && event.isAltPressed &&
                            (event.key == Key.Enter || event.key == Key.NumPadEnter)
                        ) {
                            if (event.type == KeyEventType.KeyDown) controls?.let { it.onFullscreen(!it.fullscreen) }
                            return@onPreviewKeyEvent true
                        }
                        clip?.let { c ->
                            val taken = clipKeys.takes(
                                event,
                                onPanel = { c.showPanel() },
                                onSendAndPaste = { scope.launch { sendAndPaste(c, ::send) } },
                            )
                            if (taken) return@onPreviewKeyEvent true
                        }
                        val frames = hardwareTyping.frames(event) ?: return@onPreviewKeyEvent false
                        frames.forEach(::send)
                        true
                    }
                    .onSizeChanged { surfaceSize = it }
                    .onGloballyPositioned { surfaceAt = it.positionInRoot() }
                    // Dropped on the desktop (ADR-0039): at the screen's pixel under the point.
                    .acceptDrops(enabled = { remote != null && tab.desktopDrop?.enabled == true }) { x, y, items ->
                        val vp = viewport(screenView.value, surfaceSize) ?: return@acceptDrops false
                        val (sx, sy) = vp.toScreen(x - surfaceAt.x, y - surfaceAt.y)
                        tab.desktopDrop?.drop(0, sx, sy, items) == true
                    }
                    .then(
                        if (remote != null) {
                            Modifier.pointerInput(tab.id) {
                                mouseOnScreen(
                                    viewport = {
                                        // A mouse points at what it sees: the view stays put
                                        // under it and pans only at the edges.
                                        if (pan == null) pan = viewport(screenView.value, surfaceSize)?.let { Offset(it.focusX, it.focusY) }
                                        viewport(screenView.value, surfaceSize)
                                    },
                                    onHover = { hovering = it },
                                    onMove = { mouseAt = it },
                                    onPress = { surfaceFocus.requestFocus() },
                                    onZoomWheel = { up ->
                                        currentControls?.let { c -> (if (up) c.zoomIn() else c.zoomOut())?.let(c.onZoom) }
                                    },
                                    send = ::send,
                                )
                            }
                        } else {
                            Modifier
                        },
                    )
                    .pointerInput(tab.id) {
                        val slop = viewConfiguration.touchSlop
                        val holdMillis = viewConfiguration.longPressTimeoutMillis
                        awaitEachGesture {
                            val first = awaitFirstDown(requireUnconsumed = false)
                            // On a remote desktop a mouse points at the screen (mouseOnScreen).
                            if (remote != null && first.type == PointerType.Mouse) return@awaitEachGesture
                            if (!isAndroidRuntime()) surfaceFocus.requestFocus()
                            // Touch moves the remote cursor: the view follows it again.
                            pan = null
                            mouseAt = null
                            panelOpen = false
                            motion.reset()
                            when (val start = decideGesture(slop, holdMillis)) {
                                is Gesture.Tap -> click(
                                    when (start.fingers) {
                                        1 -> InputKeys.BUTTON_LEFT
                                        2 -> InputKeys.BUTTON_RIGHT
                                        else -> InputKeys.BUTTON_MIDDLE
                                    },
                                )
                                Gesture.Hold -> {
                                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                                    send(AgentFrame.PointerButton(InputKeys.BUTTON_LEFT, pressed = true))
                                    track(first.uptimeMillis, dragging = true, scrolling = false, density.density, motion, ::send)
                                    send(AgentFrame.PointerButton(InputKeys.BUTTON_LEFT, pressed = false))
                                }
                                is Gesture.Slide -> {
                                    val before = zoom
                                    track(
                                        first.uptimeMillis, dragging = false, scrolling = start.fingers >= 2,
                                        density.density, motion, ::send,
                                        // Pinching zooms a remote screen on a phone.
                                        pinch = if (remote != null && phone) ({ ratio -> zoom = (zoom * ratio).coerceIn(1f, MAX_DESKTOP_ZOOM) }) else null,
                                    )
                                    if (zoom != before) onViewChange { it.copy(zoom = zoom) }
                                }
                                Gesture.Done -> Unit
                            }
                        }
                    },
                contentAlignment = Alignment.Center,
            ) {
                if (remote != null) {
                    RemoteScreenCanvas(
                        screenView,
                        viewport = { viewport(screenView.value, surfaceSize) },
                        dimmed = status.phase != TabPhase.CONNECTED || pad.blocked,
                        showCursor = !hovering,
                        cursorMinScale = density.density,
                    )
                    // Over the image, only what keeps it from being live.
                    if (status.phase != TabPhase.CONNECTED || !pad.ready || pad.blocked) {
                        Box(Modifier.background(TitanColors.TerminalBg.copy(alpha = 0.85f))) {
                            SurfaceMessage(status, pad, remote = true)
                        }
                    }
                } else {
                    SurfaceMessage(status, pad)
                }
            }

            // Siblings over the surface: what they cover does not reach the desktop.
            if (remote != null && controls != null) {
                if (cropped && minimap) {
                    ScreenMinimap(
                        screenView,
                        viewport = { viewport(screenView.value, surfaceSize) },
                        onHide = { controls.onMinimap(false) },
                        modifier = Modifier.align(Alignment.BottomEnd).padding(TitanDimens.SpaceLg),
                    )
                }
                if (fullscreen && !phone) {
                    FullscreenBar(
                        controls = controls,
                        title = tab.title,
                        quality = quality,
                        live = status.phase == TabPhase.CONNECTED && !pad.blocked,
                        at = barAt,
                        onMove = { barAt = it },
                        onMoved = { onViewChange { it.copy(barX = barAt.x, barY = barAt.y) } },
                        hides = barHides,
                        onHides = { on ->
                            barHides = on
                            onViewChange { it.copy(barHides = on) }
                        },
                        modifier = Modifier.fillMaxSize(),
                    )
                    FullscreenHint(Modifier.align(Alignment.BottomCenter).padding(bottom = TitanDimens.SpaceXxl))
                }
                if (fullscreen && phone) {
                    Column(Modifier.align(Alignment.TopEnd).padding(TitanDimens.SpaceSm)) {
                        FloatingGlyph("[≡]", onClick = { panelOpen = !panelOpen })
                    }
                    Column(Modifier.align(Alignment.BottomEnd).padding(TitanDimens.SpaceSm)) {
                        FloatingGlyph("[⌨]", onClick = { bottomShown = !bottomShown })
                    }
                }
                if (clip != null && clipPanel) {
                    ClipboardPanel(
                        clip,
                        onClose = { clip.showPanel(false) },
                        onSendAndPaste = { scope.launch { sendAndPaste(clip, ::send) } },
                        modifier = Modifier.align(Alignment.TopCenter).padding(TitanDimens.SpaceSm)
                            .verticalScroll(rememberScrollState()),
                    )
                }
                clipNotice?.let { text ->
                    Row(
                        Modifier.align(Alignment.BottomCenter).padding(TitanDimens.SpaceSm)
                            .background(TitanColors.Canvas.copy(alpha = 0.92f))
                            .padding(horizontal = TitanDimens.SpaceSm, vertical = TitanDimens.SpaceXs),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("[!]", style = MaterialTheme.typography.bodyLarge, color = TitanColors.Warning)
                        Spacer(Modifier.width(TitanDimens.SpaceSm))
                        Text(text, style = MaterialTheme.typography.bodySmall, color = TitanColors.Warning)
                        Text(
                            "[x]",
                            style = MaterialTheme.typography.bodyLarge,
                            color = TitanColors.Mute,
                            modifier = Modifier.clickable { tab.dismissClipNotice() }.padding(horizontal = TitanDimens.SpaceXs),
                        )
                    }
                }
                if (panelOpen && phone) {
                    ViewerPanel(
                        controls,
                        Modifier
                            .align(Alignment.TopCenter)
                            .then(if (fullscreen) Modifier.padding(end = TitanDimens.TouchTarget + TitanDimens.SpaceSm) else Modifier),
                    )
                }
            }
        }
        LaunchedEffect(tab.id) { if (!isAndroidRuntime()) surfaceFocus.requestFocus() }

        // A mouse resting near an edge of a cropped screen pans the view there,
        // and the remote pointer stays under it.
        if (remote != null) {
            LaunchedEffect(tab.id) {
                var last = 0L
                while (true) {
                    withFrameNanos { now ->
                        val seconds = if (last == 0L) 0f else ((now - last) / 1e9f).coerceAtMost(0.1f)
                        last = now
                        val at = mouseAt ?: return@withFrameNanos
                        val vp = viewport(screenView.value, surfaceSize) ?: return@withFrameNanos
                        if (!hovering || !vp.cropped || seconds <= 0f) return@withFrameNanos
                        val (fx, fy) = vp.edgePan(at.x, at.y, seconds, edge = EDGE_PAN_BAND_DP * density.density)
                        if (fx == vp.focusX && fy == vp.focusY) return@withFrameNanos
                        pan = Offset(fx, fy)
                        val moved = vp.copy(focusX = fx, focusY = fy)
                        val (x, y) = moved.toScreen(at.x, at.y)
                        send(AgentFrame.PointerTo(x, y))
                    }
                }
            }
        }

        // In a phone's full screen, the buttons and the key bar show on request.
        val bottomControls = !fullscreen || bottomShown
        if (bottomControls) Hairline()
        // A remote desktop with a mouse has its buttons already.
        if (bottomControls && (remote == null || isAndroidRuntime())) {
            Row(Modifier.fillMaxWidth().height(56.dp)) {
                listOf(
                    "izquierdo" to InputKeys.BUTTON_LEFT,
                    "central" to InputKeys.BUTTON_MIDDLE,
                    "derecho" to InputKeys.BUTTON_RIGHT,
                ).forEachIndexed { i, (label, button) ->
                    if (i > 0) Box(Modifier.width(TitanDimens.Hairline).fillMaxHeight().background(TitanColors.HairlineStrong))
                    MouseButton(
                        label,
                        onDown = { send(AgentFrame.PointerButton(button, pressed = true)) },
                        onUp = { send(AgentFrame.PointerButton(button, pressed = false)) },
                        modifier = Modifier.weight(if (button == InputKeys.BUTTON_MIDDLE) 0.6f else 1f).fillMaxSize(),
                    )
                }
            }
            Hairline()
        }

        // The key bar and the system keyboard are the phone's: on the
        // desktop, as in the terminal, the physical keyboard has every key.
        if (bottomControls && isAndroidRuntime()) {
            val ime = WindowInsets.ime
            val keyboardVisible by remember(ime, density) { derivedStateOf { ime.getBottom(density) > 0 } }
            Column(Modifier.fillMaxWidth().background(TitanColors.Canvas)) {
                KeyBarRow(
                    keys = keyBar,
                    inTerminal = false,
                    sticky = typing.sticky,
                    onKey = { key ->
                        if (key.action == KeyBarAction.Paste && clip != null && clip.active.value && clip.hasImageOnly()) {
                            // An image cannot be typed: the destination's app pastes it from its clipboard.
                            scope.launch { sendAndPaste(clip, ::send) }
                        } else {
                            typing.press(key) { clipboard.getText()?.text }
                        }
                    },
                    onConfigure = onConfigureKeyBar,
                    keyboardVisible = keyboardVisible,
                    onToggleKeyboard = {
                        if (keyboardVisible) {
                            keyboardController?.hide()
                        } else {
                            keyboardFocus.requestFocus()
                            keyboardController?.show()
                        }
                    },
                    suggestions = softKeyboard.suggestions,
                    onToggleSuggestions = softKeyboard.onToggle.takeIf { softKeyboard.showToggle },
                    onClipboard = clip?.let { c -> { c.showPanel() } },
                    clipboardOpen = clipPanel,
                )
                SoftKeyboardCapture(
                    focusRequester = keyboardFocus,
                    suggestions = softKeyboard.suggestions,
                    onText = { typing.text(it) },
                    onEnter = { typing.key(InputKeys.ENTER) },
                    onBackspace = { typing.key(InputKeys.BACKSPACE) },
                )
            }
        }
    }
}

/** How a touch started, decided before it reaches the touch slop or the hold timeout. */
private sealed interface Gesture {
    /** Every finger lifted without moving: a click, with as many fingers as touched. */
    data class Tap(val fingers: Int) : Gesture

    /** One finger held still: the left button goes down, to drag. */
    data object Hold : Gesture

    /** The fingers moved: the pointer with one, scrolling with more. */
    data class Slide(val fingers: Int) : Gesture

    /** Several fingers held still and lifted: nothing to do. */
    data object Done : Gesture
}

private suspend fun AwaitPointerEventScope.decideGesture(slop: Float, holdMillis: Long): Gesture {
    var fingers = 1
    var travel = 0f
    val decided = withTimeoutOrNull(holdMillis) {
        while (true) {
            val event = awaitPointerEvent()
            val down = event.changes.filter { it.pressed }
            fingers = maxOf(fingers, down.size)
            if (down.isEmpty()) return@withTimeoutOrNull Gesture.Tap(fingers)
            travel += averageChange(down).getDistance()
            event.changes.forEach { it.consume() }
            if (travel > slop) return@withTimeoutOrNull Gesture.Slide(fingers)
        }
        @Suppress("UNREACHABLE_CODE")
        Gesture.Done
    }
    if (decided != null) return decided
    if (fingers == 1) return Gesture.Hold
    // Several fingers held still: scroll if they start moving, else nothing.
    return Gesture.Slide(fingers)
}

/**
 * Follows the gesture until every finger lifts: the pointer while [dragging]
 * or with one finger, scrolling with two or more. Once scrolling, it stays so,
 * so lifting the fingers one by one does not nudge the pointer.
 */
private suspend fun AwaitPointerEventScope.track(
    startMillis: Long,
    dragging: Boolean,
    scrolling: Boolean,
    density: Float,
    motion: MousepadMotion,
    send: (AgentFrame) -> Unit,
    pinch: ((ratio: Float) -> Unit)? = null,
) {
    var last = startMillis
    var scroll = scrolling && !dragging
    // Two fingers spreading or closing past a margin pinch instead of scrolling.
    var startSpread = 0f
    var pinching = false
    while (true) {
        val event = awaitPointerEvent()
        val down = event.changes.filter { it.pressed }
        if (down.isEmpty()) return
        if (pinch != null && down.size >= 2) {
            val spread = (down[0].position - down[1].position).getDistance()
            val before = (down[0].previousPosition - down[1].previousPosition).getDistance()
            if (startSpread == 0f) startSpread = before
            if (!pinching && startSpread > 0f && abs(spread / startSpread - 1f) > PINCH_START) pinching = true
            if (pinching) {
                if (before > 0f && spread > 0f) pinch(spread / before)
                event.changes.forEach { it.consume() }
                continue
            }
        }
        val now = down.first().uptimeMillis
        val elapsed = (now - last).coerceAtLeast(1)
        last = now
        if (!dragging && down.size >= 2) scroll = true
        val delta = averageChange(down) / density
        val frame = if (scroll) motion.scroll(delta.x, delta.y) else motion.move(delta.x, delta.y, elapsed)
        frame?.let(send)
        event.changes.forEach { it.consume() }
    }
}

/** How far two fingers spread or close, as a share of their first distance, before they pinch. */
private const val PINCH_START = 0.12f

private fun averageChange(changes: List<PointerInputChange>): Offset {
    if (changes.isEmpty()) return Offset.Zero
    var sum = Offset.Zero
    changes.forEach { sum += it.positionChange() }
    return sum / changes.size.toFloat()
}

/**
 * The phase, and a warning while the desktop is out of reach. Tapping the text
 * unfolds the technical cause behind it, when there is one ([onToggleCause]).
 */
@Composable
private fun MousepadStatusStrip(
    status: TabStatus,
    quality: ConnectionQuality,
    pad: MousepadStatus,
    onReconnect: () -> Unit,
    causeOpen: Boolean,
    onToggleCause: (() -> Unit)?,
    trailing: (@Composable () -> Unit)? = null,
) {
    val (marker, color, label) = when {
        status.phase == TabPhase.CONNECTED && pad.blocked -> Triple("[!]", TitanColors.Warning, "Escritorio bloqueado")
        status.phase == TabPhase.CONNECTED -> Triple("[+]", TitanColors.Success, "Conectado al escritorio")
        status.phase == TabPhase.CONNECTING -> Triple("[-]", TitanColors.Warning, "Conectando…")
        status.phase == TabPhase.RECONNECTING -> Triple("[-]", TitanColors.Warning, "Reconectando…")
        status.phase == TabPhase.PAUSED -> Triple("[-]", TitanColors.Mute, "En pausa")
        status.phase == TabPhase.DISCONNECTED -> Triple("[x]", TitanColors.Danger, "Caída")
        else -> Triple("[x]", TitanColors.Danger, "Fallo")
    }
    Row(
        Modifier
            .fillMaxWidth()
            .background(TitanColors.Canvas)
            .padding(horizontal = TitanDimens.SpaceMd, vertical = TitanDimens.SpaceXs),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // A blocked desktop keeps its [!]: the bar is for a plain live connection.
        val live = status.phase == TabPhase.CONNECTED && !pad.blocked
        if (live) {
            ConnectionQualityBar(quality)
        } else {
            Text(marker, fontFamily = MaterialTheme.typography.bodyLarge.fontFamily, color = color, fontSize = 13.sp)
        }
        Spacer(Modifier.width(TitanDimens.SpaceSm))
        Text(
            when {
                live && quality.grade != QualityGrade.GOOD -> quality.label
                status.phase == TabPhase.CONNECTED -> label
                else -> status.detail ?: label
            },
            style = MaterialTheme.typography.labelSmall,
            color = if (causeOpen) TitanColors.Accent else TitanColors.Mute,
            maxLines = 1,
            modifier = Modifier
                .weight(1f)
                .then(if (onToggleCause != null) Modifier.clickable(onClick = onToggleCause) else Modifier),
        )
        trailing?.invoke()
        if (status.phase == TabPhase.RECONNECTING || status.phase == TabPhase.DISCONNECTED || status.phase == TabPhase.FAILED) {
            Text(
                "reconectar",
                style = MaterialTheme.typography.labelSmall,
                color = TitanColors.Accent,
                modifier = Modifier.clickable(onClick = onReconnect).padding(horizontal = TitanDimens.SpaceXs),
            )
        }
    }
}

/**
 * What the surface says: the gestures, or why input does not reach the
 * desktop. Over a [remote] screen, a drop says the image is the last one seen.
 */
@Composable
private fun SurfaceMessage(status: TabStatus, pad: MousepadStatus, remote: Boolean = false) {
    val (text, color) = when {
        status.phase == TabPhase.FAILED || status.phase == TabPhase.DISCONNECTED ->
            (status.detail ?: "Sin conexión con el destino.") to TitanColors.Danger
        remote && status.phase == TabPhase.RECONNECTING ->
            "Reconectando… La imagen es la última que llegó." to TitanColors.Warning
        status.phase != TabPhase.CONNECTED || !pad.ready ->
            "Preparando el escritorio del destino…" to TitanColors.Mute
        pad.blocked && remote ->
            ("El PC está bloqueado o muestra un aviso de seguridad (UAC). El escritorio remoto no ve esa " +
                "pantalla: desbloquéalo en el PC. La imagen es la última que llegó.") to TitanColors.Warning
        pad.blocked ->
            ("El PC está bloqueado o muestra un aviso de seguridad (UAC). El mouse pad no llega a esa " +
                "pantalla: desbloquéalo en el PC.") to TitanColors.Warning
        else ->
            ("Un dedo: mover · toca: clic\nDos dedos: scroll · toca con dos: clic derecho\n" +
                "Mantén pulsado: arrastrar") to TitanColors.Stone
    }
    Text(
        text,
        style = MaterialTheme.typography.bodySmall,
        color = color,
        textAlign = TextAlign.Center,
        modifier = Modifier.padding(TitanDimens.SpaceXl),
    )
}

/** How deep, in dp, the band along a cropped screen's edges is where a resting mouse pans it. */
private const val EDGE_PAN_BAND_DP = 48f

/**
 * The remote screen (ADR-0029) as [viewport] places it, with the
 * remote cursor on top when [showCursor]. The cursor is drawn at least
 * [cursorMinScale] view pixels per screen pixel, so it stays visible on a
 * phone that shows a large screen small. [dimmed] while not connected: it is
 * the last image seen, not the live one. [screen] is read while drawing, so a
 * new frame or cursor position only redraws.
 */
@Composable
private fun RemoteScreenCanvas(
    screen: State<ScreenView>,
    viewport: () -> ScreenViewport?,
    dimmed: Boolean,
    showCursor: Boolean,
    cursorMinScale: Float,
) {
    Canvas(Modifier.fillMaxSize()) {
        val view = screen.value
        val surface = view.surface ?: return@Canvas
        val vp = viewport() ?: return@Canvas
        if (vp.scale <= 0f) return@Canvas
        drawScreenSurface(
            surface,
            vp.offsetX,
            vp.offsetY,
            vp.scale,
            alpha = if (dimmed) 0.45f else 1f,
            filterQuality = if (vp.scale < 1f) FilterQuality.Medium else FilterQuality.Low,
        )
        val cursor = view.cursor
        if (showCursor && view.cursorVisible && cursor != null) {
            val s = maxOf(vp.scale, cursorMinScale)
            val x = vp.offsetX + view.cursorX * vp.scale - cursor.hotX * s
            val y = vp.offsetY + view.cursorY * vp.scale - cursor.hotY * s
            drawScreenSurface(cursor.surface, x.roundToInt().toFloat(), y.roundToInt().toFloat(), s)
        }
    }
}

/**
 * A mouse over a remote screen (ADR-0029): moves put the remote pointer under
 * it ([AgentFrame.PointerTo]), its buttons and wheel go as they are. Touch is
 * left to the touchpad gestures.
 */
private suspend fun androidx.compose.ui.input.pointer.PointerInputScope.mouseOnScreen(
    viewport: () -> ScreenViewport?,
    onHover: (Boolean) -> Unit,
    onMove: (Offset?) -> Unit,
    onPress: () -> Unit,
    onZoomWheel: (up: Boolean) -> Unit,
    send: (AgentFrame) -> Unit,
) = awaitPointerEventScope {
    var buttons = 0
    var lastX = -1
    var lastY = -1
    while (true) {
        val event = awaitPointerEvent()
        val change = event.changes.firstOrNull() ?: continue
        if (change.type != PointerType.Mouse) continue
        when (event.type) {
            PointerEventType.Enter -> onHover(true)
            PointerEventType.Exit -> {
                onHover(false)
                onMove(null)
                continue
            }
        }
        val vp = viewport() ?: continue
        if (event.type == PointerEventType.Scroll) {
            val d = change.scrollDelta
            // Ctrl+Alt+wheel is the viewer's zoom, not the desktop's.
            if (event.keyboardModifiers.isCtrlPressed && event.keyboardModifiers.isAltPressed) {
                if (d.y != 0f) onZoomWheel(d.y < 0f)
                change.consume()
                continue
            }
            val dx = (d.x * WHEEL_NOTCH).roundToInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
            val dy = (-d.y * WHEEL_NOTCH).roundToInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
            if (dx != 0 || dy != 0) send(AgentFrame.Scroll(dx, dy))
            change.consume()
            continue
        }
        onHover(true)
        onMove(change.position)
        val (x, y) = vp.toScreen(change.position.x, change.position.y)
        if (x != lastX || y != lastY) {
            send(AgentFrame.PointerTo(x, y))
            lastX = x
            lastY = y
        }
        val now = (if (event.buttons.isPrimaryPressed) 1 else 0) or
            (if (event.buttons.isSecondaryPressed) 2 else 0) or
            (if (event.buttons.isTertiaryPressed) 4 else 0)
        if (now and buttons.inv() != 0) onPress()
        for ((bit, button) in MOUSE_BUTTONS) {
            if ((now xor buttons) and bit != 0) send(AgentFrame.PointerButton(button, pressed = now and bit != 0))
        }
        buttons = now
        event.changes.forEach { it.consume() }
    }
}

/** A wheel notch in the protocol's units. */
private const val WHEEL_NOTCH = 120f

private val MOUSE_BUTTONS = listOf(
    1 to InputKeys.BUTTON_LEFT,
    2 to InputKeys.BUTTON_RIGHT,
    4 to InputKeys.BUTTON_MIDDLE,
)

/** A mouse button: down while the finger is on it, so it can be held to drag. */
@Composable
private fun MouseButton(label: String, onDown: () -> Unit, onUp: () -> Unit, modifier: Modifier) {
    var pressed by remember { mutableStateOf(false) }
    Box(
        modifier
            .background(if (pressed) TitanColors.Accent.copy(alpha = 0.15f) else TitanColors.Surface)
            .pointerInput(Unit) {
                detectTapGestures(onPress = {
                    pressed = true
                    onDown()
                    tryAwaitRelease()
                    onUp()
                    pressed = false
                })
            },
        contentAlignment = Alignment.Center,
    ) {
        Text(label, style = MaterialTheme.typography.labelSmall, color = if (pressed) TitanColors.Accent else TitanColors.Body)
    }
}

/**
 * A physical keyboard (on the desktop app, or plugged into the phone) typing
 * on the mouse pad: its keys, with the modifiers it holds.
 *
 * The keys without a character, and shortcuts (a letter or digit with Ctrl,
 * Alt or Win), go out when pressed. Characters come, on the desktop, from the
 * event that follows the press with what the keyboard typed ([typedEvents]):
 * AltGr+E types €, and the press of AltGr itself nothing. Without an input
 * method, AWT does not compose dead keys (´ then u types u), so they are
 * composed here ([DeadKey]). Android composes the character into the press
 * itself.
 */
internal class HardwareTyping(private val typedEvents: Boolean = !isAndroidRuntime()) {
    // The press went out as a shortcut: the character typed after it is its own.
    private var shortcut = false

    // A dead key pressed and no character typed since: the accent of the next one.
    private var dead: DeadKey? = null

    /** The frames for [event], or null for events it does not handle. */
    fun frames(event: KeyEvent): List<AgentFrame>? = when (event.type) {
        KeyEventType.KeyDown -> pressed(event)
        // A desktop key typed event (Compose has no type of its own for it).
        KeyEventType.Unknown -> if (typedEvents) typed(event) else null
        else -> null
    }

    private fun pressed(event: KeyEvent): List<AgentFrame>? {
        shortcut = false
        var mods = 0
        if (event.isCtrlPressed) mods = mods or InputKeys.MOD_CTRL
        if (event.isAltPressed) mods = mods or InputKeys.MOD_ALT
        if (event.isMetaPressed) mods = mods or InputKeys.MOD_META
        HARDWARE_KEYS[event.key]?.let { key ->
            if (event.isShiftPressed) mods = mods or InputKeys.MOD_SHIFT
            dead = null
            return listOf(AgentFrame.Key(key, mods))
        }
        var codePoint = event.utf16CodePoint
        // Some platforms report Ctrl+letter as its control character (Ctrl+C = 3).
        if (event.isCtrlPressed && codePoint in 1..26) codePoint += 'a'.code - 1
        if (!typedEvents) {
            // Android gives no character for a letter or digit with Ctrl or Win held.
            if (codePoint == 0 && mods != 0) {
                codePoint = SHORTCUT_KEYS[event.key]?.code ?: return null
                if (event.isShiftPressed) mods = mods or InputKeys.MOD_SHIFT
            }
            if (!isText(codePoint)) return null
            return MousepadTyping.typed(text(codePoint), mods)
        }
        val char = codePoint.takeIf { it in 0x20..0x7e }?.toChar()
        if (mods != 0 && char != null && InputKeys.forChar(char) != null) {
            if (event.isShiftPressed) mods = mods or InputKeys.MOD_SHIFT
            shortcut = true
            dead = null
            return MousepadTyping.typed(char.toString(), mods)
        }
        // Maybe a dead key: if a character follows the press, it was not.
        val accent = DeadKey.of(codePoint) ?: return null
        val pending = dead
        // Pressed twice, a dead key types its accent alone, as layouts do.
        dead = accent.takeIf { it != pending }
        return pending?.let { MousepadTyping.typed(it.spacing.toString(), 0) } ?: emptyList()
    }

    private fun typed(event: KeyEvent): List<AgentFrame>? {
        if (shortcut) {
            shortcut = false
            return emptyList()
        }
        val codePoint = event.utf16CodePoint
        if (!isText(codePoint)) return null
        val accent = dead ?: return MousepadTyping.typed(text(codePoint), 0)
        dead = null
        val out = when {
            // The key types the accent itself (´ on a layout without dead keys).
            DeadKey.of(codePoint) == accent -> text(codePoint)
            // An input method composed it already.
            DeadKey.isComposed(codePoint) -> text(codePoint)
            codePoint == ' '.code -> accent.spacing.toString()
            else -> accent.compose(codePoint)?.toString() ?: (accent.spacing + text(codePoint))
        }
        return MousepadTyping.typed(out, 0)
    }

    private fun text(codePoint: Int): String = buildString { appendCodePointCompat(codePoint) }

    /**
     * Whether [codePoint] is a character to type: not a control character,
     * nor what a key without one reports (AWT's CHAR_UNDEFINED, 0xFFFF, on
     * the press of Shift or AltGr).
     */
    private fun isText(codePoint: Int): Boolean =
        codePoint >= 0x20 && codePoint != 0x7f && codePoint != 0xFFFF && codePoint !in 0xD800..0xDFFF
}

/**
 * The dead keys a desktop keyboard may have: the characters their press
 * reports (AWT on Linux gives the spacing modifier letter, ˊ for the acute;
 * others the plain accent), the accent they type alone and the letters they
 * compose, as pairs of letter and result.
 */
internal enum class DeadKey(val spacing: Char, reported: String, letters: String) {
    ACUTE('´', "\u02CA\u00B4", "aáeéiíoóuúyýAÁEÉIÍOÓUÚYÝcćCĆnńNŃsśSŚzźZŹ"),
    GRAVE('`', "\u02CB`", "aàeèiìoòuùAÀEÈIÌOÒUÙ"),
    CIRCUMFLEX('^', "\u02C6^", "aâeêiîoôuûAÂEÊIÎOÔUÛ"),
    DIAERESIS('¨', "\u00A8", "aäeëiïoöuüyÿAÄEËIÏOÖUÜ"),
    TILDE('~', "\u02DC~", "aãoõnñAÃOÕNÑ"),
    CEDILLA('¸', "\u00B8", "cçCÇ"),
    RING('˚', "\u02DA", "aåAÅuůUŮ"),
    CARON('ˇ', "\u02C7", "cčCČsšSŠzžZŽeěEĚrřRŘnňNŇ"),
    ;

    private val reportedAs = reported.toSet()
    private val composed = letters.chunked(2).associate { it[0] to it[1] }

    /** [codePoint] with this accent, or null when there is no such letter. */
    fun compose(codePoint: Int): Char? = codePoint.takeIf { it <= 0xFFFF }?.let { composed[it.toChar()] }

    companion object {
        private val results = entries.flatMap { it.composed.values }.toSet()

        /** The dead key whose press reports [codePoint], if any. */
        fun of(codePoint: Int): DeadKey? =
            codePoint.takeIf { it <= 0xFFFF }?.let { cp -> entries.firstOrNull { cp.toChar() in it.reportedAs } }

        /** Whether [codePoint] is a letter a dead key composes. */
        fun isComposed(codePoint: Int): Boolean = codePoint <= 0xFFFF && codePoint.toChar() in results
    }
}

private fun StringBuilder.appendCodePointCompat(codePoint: Int) {
    if (codePoint <= 0xFFFF) {
        append(codePoint.toChar())
    } else {
        val v = codePoint - 0x10000
        append((0xD800 + (v shr 10)).toChar())
        append((0xDC00 + (v and 0x3FF)).toChar())
    }
}

/** The character of each key that makes a shortcut, whatever is held with it. */
private val SHORTCUT_KEYS: Map<Key, Char> = mapOf(
    Key.A to 'a', Key.B to 'b', Key.C to 'c', Key.D to 'd', Key.E to 'e',
    Key.F to 'f', Key.G to 'g', Key.H to 'h', Key.I to 'i', Key.J to 'j',
    Key.K to 'k', Key.L to 'l', Key.M to 'm', Key.N to 'n', Key.O to 'o',
    Key.P to 'p', Key.Q to 'q', Key.R to 'r', Key.S to 's', Key.T to 't',
    Key.U to 'u', Key.V to 'v', Key.W to 'w', Key.X to 'x', Key.Y to 'y',
    Key.Z to 'z', Key.Zero to '0', Key.One to '1', Key.Two to '2', Key.Three to '3',
    Key.Four to '4', Key.Five to '5', Key.Six to '6', Key.Seven to '7', Key.Eight to '8',
    Key.Nine to '9',
)

private val HARDWARE_KEYS: Map<Key, Int> = mapOf(
    Key.Enter to InputKeys.ENTER,
    Key.NumPadEnter to InputKeys.ENTER,
    Key.Escape to InputKeys.ESCAPE,
    Key.Backspace to InputKeys.BACKSPACE,
    Key.Tab to InputKeys.TAB,
    Key.Delete to InputKeys.DELETE,
    Key.Insert to InputKeys.INSERT,
    Key.MoveHome to InputKeys.HOME,
    Key.MoveEnd to InputKeys.END,
    Key.PageUp to InputKeys.PAGE_UP,
    Key.PageDown to InputKeys.PAGE_DOWN,
    Key.DirectionLeft to InputKeys.ARROW_LEFT,
    Key.DirectionRight to InputKeys.ARROW_RIGHT,
    Key.DirectionUp to InputKeys.ARROW_UP,
    Key.DirectionDown to InputKeys.ARROW_DOWN,
    Key.F1 to InputKeys.function(1),
    Key.F2 to InputKeys.function(2),
    Key.F3 to InputKeys.function(3),
    Key.F4 to InputKeys.function(4),
    Key.F5 to InputKeys.function(5),
    Key.F6 to InputKeys.function(6),
    Key.F7 to InputKeys.function(7),
    Key.F8 to InputKeys.function(8),
    Key.F9 to InputKeys.function(9),
    Key.F10 to InputKeys.function(10),
    Key.F11 to InputKeys.function(11),
    Key.F12 to InputKeys.function(12),
)
