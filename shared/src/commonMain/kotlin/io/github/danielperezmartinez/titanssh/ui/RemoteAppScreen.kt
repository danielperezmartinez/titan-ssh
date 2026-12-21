package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import kotlinx.coroutines.flow.MutableStateFlow
import androidx.compose.animation.core.AnimationState
import androidx.compose.animation.core.animateDecay
import androidx.compose.animation.core.exponentialDecay
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.PointerInputScope
import androidx.compose.ui.input.pointer.PointerType
import androidx.compose.ui.input.pointer.isPrimaryPressed
import androidx.compose.ui.input.pointer.isSecondaryPressed
import androidx.compose.ui.input.pointer.isTertiaryPressed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntSize
import io.github.danielperezmartinez.titanssh.config.ConfigController
import io.github.danielperezmartinez.titanssh.config.MAX_DESKTOP_ZOOM
import io.github.danielperezmartinez.titanssh.terminal.AgentFrame
import io.github.danielperezmartinez.titanssh.terminal.AppsCodec
import io.github.danielperezmartinez.titanssh.terminal.AppsFrame
import io.github.danielperezmartinez.titanssh.terminal.InputKeys
import io.github.danielperezmartinez.titanssh.terminal.KeyBar
import io.github.danielperezmartinez.titanssh.terminal.KeyBarAction
import io.github.danielperezmartinez.titanssh.terminal.MousepadTyping
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppWindow
import io.github.danielperezmartinez.titanssh.terminal.SessionTab
import io.github.danielperezmartinez.titanssh.terminal.TabPhase
import io.github.danielperezmartinez.titanssh.terminal.drawScreenSurface
import io.github.danielperezmartinez.titanssh.terminal.topOf
import io.github.danielperezmartinez.titanssh.theme.TitanColors
import io.github.danielperezmartinez.titanssh.theme.TitanDimens
import io.github.danielperezmartinez.titanssh.theme.TitanTheme
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * A remote app's window as a phone app of its own (ADR-0035): window [key] of
 * [tab] fills the screen, with the key bar and the system keyboard below. The
 * host's window takes this view's size and density, and the app's dialogs show
 * over it.
 * Fingers act on the window itself: a tap clicks, a slide scrolls, holding is
 * the right button, holding and moving drags, and two fingers zoom and pan. A
 * mouse works as on the desktop.
 *
 * [onGone] is called when the window closes on the host, [onMinimize] when its
 * own button minimizes it, and [onOpen] with a window that using the app opened.
 */
@Composable
fun RemoteAppScreen(
    tab: SessionTab,
    key: Long,
    controller: ConfigController,
    onGone: () -> Unit,
    onMinimize: () -> Unit,
    onOpen: (RemoteAppWindow) -> Unit,
) = TitanTheme {
    val apps = tab.remoteApps ?: return@TitanTheme
    val windows by apps.windows.collectAsState()
    val status by tab.status.collectAsState()
    val config by controller.state.collectAsState()
    val root = windows.firstOrNull { it.key == key }
    val gone by rememberUpdatedState(onGone)
    LaunchedEffect(root == null) { if (root == null) gone() }
    val shown = windows.topOf(key)
    val current by rememberUpdatedState(shown)

    val density = LocalDensity.current.density
    val scope = rememberCoroutineScope()
    val haptics = LocalHapticFeedback.current
    val clipboard = LocalClipboardManager.current
    val keyboard = LocalSoftwareKeyboardController.current
    val surfaceFocus = remember { FocusRequester() }
    val keyboardFocus = remember { FocusRequester() }
    val typing = remember(tab.id) { StickyTyping(tab::sendInput) }
    val hardware = remember(tab.id) { HardwareTyping() }
    val clipKeys = remember(tab.id) { ClipboardKeys() }
    val clipPanel by (apps.clipboard?.panelOpen ?: MutableStateFlow(false)).collectAsState()

    var view by remember { mutableStateOf(IntSize.Zero) }
    // Where the window's pane is in the root, where a drop's point is told.
    var paneAt by remember { mutableStateOf(Offset.Zero) }
    // The user's zoom and the point of the area in the middle; null fits it.
    var zoomed by remember { mutableStateOf<RemoteAppPane?>(null) }
    LaunchedEffect(shown?.key) { zoomed = null }
    var lastInput by remember { mutableStateOf(0L) }

    fun pane(): RemoteAppPane? {
        val w = current ?: return null
        if (w.surface == null || view == IntSize.Zero) return null
        val area = w.shownArea()
        if (area.width <= 0 || area.height <= 0) return null
        val z = zoomed ?: return RemoteAppPane(view.width.toFloat(), view.height.toFloat(), area)
        return RemoteAppPane(view.width.toFloat(), view.height.toFloat(), area, z.zoom, z.shownX, z.shownY)
    }

    /** Sends what [make] gives for the window on show, which has a number only while connected. */
    fun toWindow(make: (Long) -> AgentFrame) {
        current?.key?.let(apps::numberOf)?.let { tab.sendInput(make(it)) }
    }

    /** View pixels per logical pixel of the host, which the wheel counts in. */
    fun logicalScale(): Float = (pane()?.scale ?: 1f) * (current?.scale ?: 1f)

    fun pointAt(at: Offset) {
        val (x, y) = pane()?.toFrame(at.x, at.y) ?: return
        toWindow { AppsFrame.Pointer(it, x.coerceIn(0, 0xFFFF), y.coerceIn(0, 0xFFFF)) }
    }

    fun button(button: Int, pressed: Boolean) {
        lastInput = windowClock()
        tab.sendInput(AgentFrame.PointerButton(button, pressed))
    }

    fun scroll(dx: Int, dy: Int) {
        if (dx != 0 || dy != 0) tab.sendInput(AgentFrame.Scroll(dx, dy))
    }

    fun resizeHost() {
        val (w, h) = phoneWindowSize(view.width, view.height, density) ?: return
        val number = apps.numberOf(key) ?: return
        tab.sendInput(
            // Drawn at the phone's density, on a screen nobody sees; an older agent only resizes it (ADR-0036).
            if (apps.ready.value != null) AppsFrame.Screen(number, w, h, (density * AppsCodec.SCALE_UNIT).roundToInt())
            else AppsFrame.Resize(number, w, h),
        )
    }

    // Keys go to the window on show, while this app is the one in front.
    val focused = LocalWindowInfo.current.isWindowFocused
    LaunchedEffect(focused, shown?.number) {
        if (focused) toWindow { AppsFrame.Focus(it) }
    }
    DisposableEffect(focused) {
        apps.clipboard?.focus(key, focused)
        onDispose { apps.clipboard?.focus(key, false) }
    }
    // The host's window takes this view's size: on opening, turning the phone,
    // raising the keyboard, coming back to it and reconnecting. A change made at
    // the host stays, and shows fitted.
    LaunchedEffect(view, focused, root?.number) {
        if (!focused || view == IntSize.Zero) return@LaunchedEffect
        delay(RESIZE_SETTLE_MILLIS)
        resizeHost()
    }
    val minimize by rememberUpdatedState(onMinimize)
    LaunchedEffect(key) {
        apps.actions.collect { (window, action) ->
            if (window != key) return@collect
            when (action) {
                AppsCodec.ACTION_MINIMIZE -> minimize()
                AppsCodec.ACTION_MAXIMIZE, AppsCodec.ACTION_RESTORE -> {
                    delay(RESIZE_SETTLE_MILLIS)
                    resizeHost()
                }
            }
        }
    }
    // A window that this app opens because of something done here ("new window").
    val open by rememberUpdatedState(onOpen)
    val inFront by rememberUpdatedState(focused)
    LaunchedEffect(key) {
        val known = apps.windows.value.map { it.key }.toMutableSet()
        apps.windows.collect { list ->
            for (w in list) {
                if (w.surface == null || !known.add(w.key)) continue
                val mine = w.parentKey == null && w.appId == list.firstOrNull { it.key == key }?.appId
                if (mine && inFront && windowClock() - lastInput < OPENED_BY_INPUT_MILLIS) open(w)
            }
        }
    }
    LaunchedEffect(Unit) { surfaceFocus.requestFocus() }

    val live = status.phase == TabPhase.CONNECTED && shown?.stale == false
    val fling = remember { Fling() }
    Column(Modifier.fillMaxSize().background(TitanColors.Canvas).windowInsetsPadding(WindowInsets.safeDrawing)) {
        Box(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .clipToBounds()
                // The frame's own empty parts are black.
                .background(Color.Black)
                .focusRequester(surfaceFocus)
                .onPreviewKeyEvent { event ->
                    apps.clipboard?.let { clip ->
                        val taken = clipKeys.takes(
                            event,
                            onPanel = { clip.showPanel() },
                            onSendAndPaste = { scope.launch { sendAndPaste(clip, tab::sendInput) } },
                        )
                        if (taken) return@onPreviewKeyEvent true
                    }
                    val frames = hardware.frames(event) ?: return@onPreviewKeyEvent false
                    lastInput = windowClock()
                    frames.forEach(tab::sendInput)
                    true
                }
                .focusable()
                .onSizeChanged { view = it }
                .onGloballyPositioned { paneAt = it.positionInRoot() }
                .acceptDrops(enabled = { apps.drop?.enabled == true && live }) { x, y, items ->
                    val (fx, fy) = pane()?.toFrame(x - paneAt.x, y - paneAt.y) ?: return@acceptDrops false
                    val number = current?.key?.let(apps::numberOf) ?: return@acceptDrops false
                    apps.drop?.drop(number, fx, fy, items) == true
                }
                .pointerInput(tab.id, key) {
                    mouseOnWindow(::pointAt, ::button, ::scroll)
                }
                .pointerInput(tab.id, key) {
                    fingersOnWindow(
                        pointAt = ::pointAt,
                        button = ::button,
                        onHold = { haptics.performHapticFeedback(HapticFeedbackType.LongPress) },
                        onTouch = { fling.stop() },
                        onScroll = { dx, dy ->
                            val (x, y) = fling.wheel(dx, dy, logicalScale())
                            scroll(x, y)
                        },
                        onFling = { vx, vy ->
                            fling.job = scope.launch {
                                fling.run(vx, vy) { dx, dy ->
                                    val (x, y) = fling.wheel(dx, dy, logicalScale())
                                    scroll(x, y)
                                }
                            }
                        },
                        onPinch = { from, to, ratio ->
                            zoomed = pane()?.pinched(from.x, from.y, to.x, to.y, ratio, MAX_DESKTOP_ZOOM)?.takeIf { it.zoom > 1.01f }
                        },
                    )
                },
            contentAlignment = Alignment.Center,
        ) {
            Canvas(Modifier.fillMaxSize()) {
                val w = shown ?: return@Canvas
                val s = w.surface ?: return@Canvas
                val p = pane() ?: return@Canvas
                if (p.scale <= 0f) return@Canvas
                val filter = when {
                    p.scale == 1f -> FilterQuality.None
                    p.scale < 1f -> FilterQuality.Medium
                    else -> FilterQuality.Low
                }
                // Only the window and its menus: the rest of the frame is empty.
                for (r in listOf(w.content) + w.shape) {
                    val x = p.left + r.x * p.scale
                    val y = p.top + r.y * p.scale
                    clipRect(x, y, x + r.width * p.scale, y + r.height * p.scale) {
                        drawScreenSurface(s, p.left, p.top, p.scale, alpha = if (live) 1f else 0.5f, filterQuality = filter)
                    }
                }
            }
            val clip = apps.clipboard
            if (clip != null && clipPanel) {
                ClipboardPanel(
                    clip,
                    onClose = { clip.showPanel(false) },
                    onSendAndPaste = { scope.launch { sendAndPaste(clip, tab::sendInput) } },
                    modifier = Modifier.align(Alignment.TopCenter).padding(TitanDimens.SpaceSm)
                        .verticalScroll(rememberScrollState()),
                )
            }
            if (!live) {
                val lost = status.phase == TabPhase.DISCONNECTED || status.phase == TabPhase.FAILED
                Column(
                    Modifier.background(TitanColors.Canvas.copy(alpha = 0.9f)).padding(TitanDimens.SpaceLg),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        if (lost) status.detail ?: "Sin conexión con el destino." else "Reconectando… La imagen es la última que llegó.",
                        style = MaterialTheme.typography.bodySmall,
                        color = if (lost) TitanColors.Danger else TitanColors.Warning,
                        textAlign = TextAlign.Center,
                    )
                    Text(
                        "reconectar",
                        style = MaterialTheme.typography.bodyMedium,
                        color = TitanColors.Accent,
                        modifier = Modifier.clickable { tab.reconnectNow() }.padding(TitanDimens.SpaceSm),
                    )
                }
            }
        }
        Hairline()
        val ime = WindowInsets.ime
        val localDensity = LocalDensity.current
        val keyboardVisible by remember(ime, localDensity) { derivedStateOf { ime.getBottom(localDensity) > 0 } }
        val keys = remember(config.settings.keyBar) { KeyBar.resolve(config.settings.keyBar) }
        KeyBarRow(
            keys = keys,
            inTerminal = false,
            sticky = typing.sticky,
            onKey = { pressed ->
                lastInput = windowClock()
                if (pressed.action == KeyBarAction.Paste && apps.clipboard?.hasImageOnly() == true) {
                    // It was offered to the host on entering: its app takes it from there.
                    MousepadTyping.typed("v", InputKeys.MOD_CTRL).forEach(tab::sendInput)
                } else {
                    typing.press(pressed) { clipboard.getText()?.text }
                }
            },
            onConfigure = null,
            keyboardVisible = keyboardVisible,
            onToggleKeyboard = {
                if (keyboardVisible) {
                    keyboard?.hide()
                } else {
                    keyboardFocus.requestFocus()
                    keyboard?.show()
                }
            },
            suggestions = config.settings.keyboardSuggestions,
            onClipboard = apps.clipboard?.let { clip -> { clip.showPanel() } },
            clipboardOpen = clipPanel,
            onToggleSuggestions = if (config.settings.keyboardSuggestionsButton) {
                { controller.setKeyboardSuggestions(!controller.state.value.settings.keyboardSuggestions) }
            } else {
                null
            },
        )
        SoftKeyboardCapture(
            focusRequester = keyboardFocus,
            suggestions = config.settings.keyboardSuggestions,
            onText = {
                lastInput = windowClock()
                typing.text(it)
            },
            onEnter = {
                lastInput = windowClock()
                typing.key(InputKeys.ENTER)
            },
            onBackspace = { typing.key(InputKeys.BACKSPACE) },
        )
    }
}

/** The wheel under a finger: what it scrolled, and what it keeps scrolling once lifted. */
private class Fling {
    var job: Job? = null
    private var restX = 0f
    private var restY = 0f

    fun stop() {
        job?.cancel()
        job = null
        restX = 0f
        restY = 0f
    }

    /** A finger's travel in view pixels as wheel units, the content following it at [scale]. */
    fun wheel(dx: Float, dy: Float, scale: Float): Pair<Int, Int> {
        val k = WHEEL_UNITS_PER_PIXEL / scale.coerceAtLeast(0.01f)
        restX -= dx * k
        restY += dy * k
        val x = restX.toInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
        val y = restY.toInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt())
        restX -= x
        restY -= y
        return x to y
    }

    /** Keeps going from [vx], [vy] (one of them 0) view pixels a second until it stops. */
    suspend fun run(vx: Float, vy: Float, onMove: (Float, Float) -> Unit) {
        val vertical = abs(vy) >= abs(vx)
        var last = 0f
        AnimationState(initialValue = 0f, initialVelocity = if (vertical) vy else vx)
            .animateDecay(exponentialDecay(frictionMultiplier = 1.3f)) {
                val delta = value - last
                last = value
                if (vertical) onMove(0f, delta) else onMove(delta, 0f)
            }
    }
}

/** Fingers on a remote window, as [RemoteAppScreen] says. A mouse is [mouseOnWindow]'s. */
private suspend fun PointerInputScope.fingersOnWindow(
    pointAt: (Offset) -> Unit,
    button: (Int, Boolean) -> Unit,
    onHold: () -> Unit,
    onTouch: () -> Unit,
    onScroll: (dx: Float, dy: Float) -> Unit,
    onFling: (vx: Float, vy: Float) -> Unit,
    onPinch: (from: Offset, to: Offset, ratio: Float) -> Unit,
) = awaitEachGesture {
    val first = awaitFirstDown(requireUnconsumed = false)
    if (first.type == PointerType.Mouse) return@awaitEachGesture
    onTouch()
    val start = first.position
    val slop = viewConfiguration.touchSlop

    // What it is: decided by moving, lifting, a second finger or holding still.
    var slide = Offset.Zero
    val kind = withTimeoutOrNull(viewConfiguration.longPressTimeoutMillis) {
        while (true) {
            val event = awaitPointerEvent()
            event.changes.forEach { it.consume() }
            val down = event.changes.filter { it.pressed }
            if (down.isEmpty()) return@withTimeoutOrNull Touch.TAP
            if (down.size > 1) return@withTimeoutOrNull Touch.PINCH
            slide = down[0].position - start
            if (slide.getDistance() > slop) return@withTimeoutOrNull Touch.SLIDE
        }
        @Suppress("UNREACHABLE_CODE")
        Touch.TAP
    } ?: Touch.HOLD

    when (kind) {
        Touch.TAP -> {
            pointAt(start)
            button(InputKeys.BUTTON_LEFT, true)
            button(InputKeys.BUTTON_LEFT, false)
        }
        Touch.HOLD -> {
            onHold()
            var dragging = false
            try {
                while (true) {
                    val event = awaitPointerEvent()
                    event.changes.forEach { it.consume() }
                    val at = event.changes.firstOrNull { it.pressed }?.position ?: break
                    if (!dragging && (at - start).getDistance() > slop) {
                        dragging = true
                        pointAt(start)
                        button(InputKeys.BUTTON_LEFT, true)
                    }
                    if (dragging) pointAt(at)
                }
                if (!dragging) {
                    pointAt(start)
                    button(InputKeys.BUTTON_RIGHT, true)
                    button(InputKeys.BUTTON_RIGHT, false)
                }
            } finally {
                if (dragging) button(InputKeys.BUTTON_LEFT, false)
            }
        }
        Touch.SLIDE, Touch.PINCH -> {
            // A slide keeps to the axis it started on.
            val vertical = abs(slide.y) >= abs(slide.x)
            val velocity = VelocityTracker()
            var pinching = kind == Touch.PINCH
            if (!pinching) {
                pointAt(start)
                if (vertical) onScroll(0f, slide.y) else onScroll(slide.x, 0f)
            }
            while (true) {
                val event = awaitPointerEvent()
                val down = event.changes.filter { it.pressed && it.previousPressed }
                if (event.changes.none { it.pressed }) break
                if (down.size > 1) {
                    pinching = true
                    val (a, b) = down
                    val before = (a.previousPosition - b.previousPosition).getDistance()
                    val now = (a.position - b.position).getDistance()
                    onPinch(
                        (a.previousPosition + b.previousPosition) / 2f,
                        (a.position + b.position) / 2f,
                        if (before > 0f && now > 0f) now / before else 1f,
                    )
                } else if (!pinching && down.isNotEmpty()) {
                    // Lifting one of two fingers does not start to scroll.
                    val move = down[0].position - down[0].previousPosition
                    velocity.addPosition(down[0].uptimeMillis, down[0].position)
                    if (vertical) onScroll(0f, move.y) else onScroll(move.x, 0f)
                }
                event.changes.forEach { it.consume() }
            }
            if (!pinching) {
                val v = velocity.calculateVelocity()
                val speed = if (vertical) v.y else v.x
                if (abs(speed) > viewConfiguration.minimumFlingVelocity) {
                    if (vertical) onFling(0f, speed) else onFling(speed, 0f)
                }
            }
        }
    }
}

private enum class Touch { TAP, HOLD, SLIDE, PINCH }

/** A mouse (or a touchpad) plugged into the phone, on a remote window: as on the desktop. */
private suspend fun PointerInputScope.mouseOnWindow(
    pointAt: (Offset) -> Unit,
    button: (Int, Boolean) -> Unit,
    scroll: (Int, Int) -> Unit,
) = awaitPointerEventScope {
    var buttons = 0
    while (true) {
        val event = awaitPointerEvent()
        val change = event.changes.firstOrNull() ?: continue
        if (change.type != PointerType.Mouse || event.type == PointerEventType.Exit) continue
        pointAt(change.position)
        if (event.type == PointerEventType.Scroll) {
            val d = change.scrollDelta
            scroll((d.x * WHEEL_NOTCH).roundToInt(), (-d.y * WHEEL_NOTCH).roundToInt())
            change.consume()
            continue
        }
        val now = (if (event.buttons.isPrimaryPressed) 1 else 0) or
            (if (event.buttons.isSecondaryPressed) 2 else 0) or
            (if (event.buttons.isTertiaryPressed) 4 else 0)
        for ((bit, code) in MOUSE_BITS) {
            if ((now xor buttons) and bit != 0) button(code, now and bit != 0)
        }
        buttons = now
        event.changes.forEach { it.consume() }
    }
}

/** The phone leaves the window [key]: on the host it goes back to its place and size (ADR-0036). */
fun SessionTab.leaveRemoteWindow(key: Long) {
    val apps = remoteApps ?: return
    if (apps.ready.value == null) return
    apps.numberOf(key)?.let { sendInput(AppsFrame.Screen(it, 0, 0, 0)) }
}

private val started = kotlin.time.TimeSource.Monotonic.markNow()

/** Milliseconds on a clock that only goes forward. */
private fun windowClock(): Long = started.elapsedNow().inWholeMilliseconds + OPENED_BY_INPUT_MILLIS

private val MOUSE_BITS = listOf(
    1 to InputKeys.BUTTON_LEFT,
    2 to InputKeys.BUTTON_RIGHT,
    4 to InputKeys.BUTTON_MIDDLE,
)

/** A wheel notch in the protocol's units. */
private const val WHEEL_NOTCH = 120f

/** Wheel units per logical pixel of the host of finger travel: a notch is about three lines of text. */
private const val WHEEL_UNITS_PER_PIXEL = 2.2f

/** How long the view's size rests before the host's window takes it. */
private const val RESIZE_SETTLE_MILLIS = 300L

/** How soon after an input here a new window of the app is taken as its doing. */
private const val OPENED_BY_INPUT_MILLIS = 3_000L
