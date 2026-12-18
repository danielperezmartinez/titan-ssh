package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.rememberScrollableState
import androidx.compose.foundation.gestures.scrollable
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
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
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.TextToolbarStatus
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.danielperezmartinez.titanssh.config.SessionScript
import io.github.danielperezmartinez.titanssh.config.listensOnNetwork
import io.github.danielperezmartinez.titanssh.terminal.AgentDiagnostics
import io.github.danielperezmartinez.titanssh.terminal.ChangedHostKey
import io.github.danielperezmartinez.titanssh.terminal.ClipboardPaste
import io.github.danielperezmartinez.titanssh.terminal.ConnectionQuality
import io.github.danielperezmartinez.titanssh.terminal.EffectiveLevel
import io.github.danielperezmartinez.titanssh.terminal.KeyBarAction
import io.github.danielperezmartinez.titanssh.terminal.KeyBarKey
import io.github.danielperezmartinez.titanssh.terminal.PasteNotice
import io.github.danielperezmartinez.titanssh.terminal.QualityGrade
import io.github.danielperezmartinez.titanssh.terminal.ResilienceStatus
import io.github.danielperezmartinez.titanssh.terminal.SessionTab
import io.github.danielperezmartinez.titanssh.terminal.Dropped
import io.github.danielperezmartinez.titanssh.terminal.TabPhase
import io.github.danielperezmartinez.titanssh.terminal.TerminalKeys
import io.github.danielperezmartinez.titanssh.terminal.TerminalMultiplexer
import io.github.danielperezmartinez.titanssh.terminal.TerminalText
import io.github.danielperezmartinez.titanssh.terminal.TerminalWheel
import io.github.danielperezmartinez.titanssh.terminal.TunnelState
import io.github.danielperezmartinez.titanssh.terminal.TunnelStatus
import io.github.danielperezmartinez.titanssh.terminal.isAndroidRuntime
import io.github.danielperezmartinez.titanssh.theme.TitanColors
import io.github.danielperezmartinez.titanssh.theme.TitanDimens
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

/**
 * How long the pane size must hold still before the grid is resized. While the
 * soft keyboard slides in the pane changes every frame; resizing the PTY on
 * each of them made the remote redraw over and over.
 */
private const val RESIZE_SETTLE_MILLIS = 150L

/**
 * Renders one [SessionTab]: the terminal grid, a status/host-key overlay, and
 * input. Keyboard input is captured on all platforms via key events (physical
 * keyboards and desktop); on Android the key bar ([KeyBarRow], the user's
 * [keyBar]) supplies the keys the soft keyboard lacks, its `[*]` calls
 * [onConfigureKeyBar], a hidden capture field brings up the soft keyboard for
 * text (as [softKeyboard] says), and a long press selects text with the system's floating Copy/Paste
 * toolbar.
 *
 * [scripts] are the ones the user can launch by hand (ADR-0013): the status
 * strip opens a menu with them while the tab is connected.
 */
@Composable
fun TerminalView(
    tab: SessionTab,
    modifier: Modifier = Modifier,
    scripts: List<SessionScript> = emptyList(),
    keyBar: List<KeyBarKey> = emptyList(),
    onConfigureKeyBar: () -> Unit = {},
    softKeyboard: SoftKeyboardSettings = SoftKeyboardSettings(),
) {
    val status by tab.status.collectAsState()
    val resilience by tab.resilience.collectAsState()
    val tunnels by tab.tunnels.collectAsState()
    val pendingHostKey by tab.pendingHostKey.collectAsState()
    val changedHostKey by tab.changedHostKey.collectAsState()
    val pasteNotice by tab.paste.notice.collectAsState()
    val scope = rememberCoroutineScope()
    val clipboard = LocalClipboardManager.current

    val monoFamily: FontFamily = MaterialTheme.typography.bodyMedium.fontFamily ?: FontFamily.Monospace
    val fontSize = (tab.resolved.appearance.fontSize ?: 13).sp

    // Sticky modifiers (InputKeys.MOD_*) from the key bar, for the next key or character.
    var sticky by remember { mutableIntStateOf(0) }

    val focusRequester = remember { FocusRequester() }
    // Android: the soft keyboard is raised by focusing the hidden capture field
    // below (a plain focusable pane never brings up the IME), so tapping the
    // terminal routes focus there and asks the controller to show it.
    val keyboardFocus = remember { FocusRequester() }
    val keyboardController = LocalSoftwareKeyboardController.current

    val viewport = remember(tab.id) { TerminalViewport() }

    // Android: touch selection with the system's floating Copy/Paste toolbar.
    val density = LocalDensity.current
    val selection = remember(tab.id, density) { TerminalSelection(handleRadius = with(density) { 10.dp.toPx() }) }
    val textToolbar = LocalTextToolbar.current
    val haptics = LocalHapticFeedback.current
    val pane = remember { PaneCoordinates() }

    fun hideMenu() {
        if (textToolbar.status == TextToolbarStatus.Shown) textToolbar.hide()
    }

    // Typing returns to the live screen; cursor keys follow the remote's DECCKM.
    fun send(bytes: ByteArray) {
        selection.clear()
        hideMenu()
        viewport.toBottom()
        val out = TerminalKeys.inCursorMode(bytes, tab.snapshot.value.applicationCursorKeys)
        scope.launch { tab.sendBytes(out) }
    }

    // Applies the sticky modifiers to a typed string, then clears them.
    fun sendTyped(textInput: String) {
        val bytes = TerminalKeys.typed(textInput, sticky)
        sticky = 0
        send(bytes)
    }

    // Dropped here (ADR-0039): text as a paste; files are uploaded and their paths written, as pasted ones.
    fun dropped(items: List<Dropped>): Boolean {
        val files = items.filterIsInstance<Dropped.File>().filter { '/' !in it.path }.map { it.source }
        val text = items.filterIsInstance<Dropped.Text>().firstOrNull()?.text
        if (files.isEmpty() && text == null) return false
        selection.clear()
        scope.launch {
            viewport.toBottom()
            if (text != null) send(TerminalKeys.paste(text, tab.snapshot.value.bracketedPaste))
            if (files.isNotEmpty()) tab.paste.files(files)
        }
        return true
    }

    // Text goes on the line as typed; an image goes to the destination by SFTP and its path is written.
    fun pasteClipboard() {
        selection.clear()
        hideMenu()
        scope.launch {
            when (val pasted = tab.paste.readClipboard()) {
                is ClipboardPaste.Text -> send(TerminalKeys.paste(pasted.text, tab.snapshot.value.bracketedPaste))
                is ClipboardPaste.Image -> {
                    viewport.toBottom()
                    tab.paste.image(pasted.png)
                }
                ClipboardPaste.Nothing, ClipboardPaste.TooBig -> Unit
            }
        }
    }

    // A key bar key: a modifier toggles, the rest go out with the sticky ones.
    fun pressKey(key: KeyBarKey) {
        when (val action = key.action) {
            is KeyBarAction.Modifier -> sticky = sticky xor action.mod
            KeyBarAction.Paste -> pasteClipboard()
            else -> key.terminalBytes(sticky)?.let { bytes ->
                sticky = 0
                send(bytes)
            }
        }
    }

    // Scrolling over a full-screen app goes to it as wheel steps (TerminalWheel),
    // one per line's height dragged; otherwise it moves the local scrollback.
    val wheelCarry = remember(tab.id) { mutableFloatStateOf(0f) }
    fun scrollPane(delta: Float, lineHeight: Float): Float {
        val snap = tab.snapshot.value
        if (!TerminalWheel.goesToRemote(snap) || lineHeight <= 0f) {
            wheelCarry.floatValue = 0f
            return viewport.scrollBy(delta)
        }
        val carry = wheelCarry.floatValue + delta
        val notches = (carry / lineHeight).toInt()
        wheelCarry.floatValue = carry - notches * lineHeight
        TerminalWheel.bytes(snap, notches, column = 0, row = snap.rows / 2)?.let { bytes ->
            scope.launch { tab.sendBytes(bytes) }
        }
        return delta
    }

    // The grid is painted cell by cell (TerminalCanvas), so the column count only
    // depends on the monospace advance, measured once the bundled font is in.
    val textStyle = remember(monoFamily, fontSize) {
        TextStyle(fontFamily = monoFamily, fontSize = fontSize, color = TerminalFg)
    }
    val cell = rememberCellMetrics(textStyle)
    val paddingX = with(density) { TitanDimens.SpaceXs.toPx() }

    /** The selection's area on the pane, in px; where its menu goes. */
    fun selectionArea(): Rect? {
        val snap = tab.snapshot.value
        val size = viewport.paneSize
        val g = terminalGeometry(snap, size.height.toFloat(), cell, paddingX, viewport.scrollBackPx) ?: return null
        return selection.bounds(snap, g, size.width.toFloat(), size.height.toFloat())
    }

    /** Opens the floating toolbar over [area] (pane px): Copy with a selection, Paste and Select all always. */
    fun showMenu(area: Rect) {
        val coords = pane.coordinates?.takeIf { it.isAttached } ?: return
        val inRoot = Rect(coords.localToRoot(area.topLeft), coords.localToRoot(area.bottomRight))
        textToolbar.showMenu(
            rect = inRoot,
            onCopyRequested = if (selection.isActive) {
                {
                    selection.range()?.let { (from, to) ->
                        clipboard.setText(AnnotatedString(TerminalText.text(tab.snapshot.value, from, to)))
                    }
                    selection.clear()
                }
            } else {
                null
            },
            onPasteRequested = { pasteClipboard() },
            onSelectAllRequested = {
                val snap = tab.snapshot.value
                TerminalText.all(snap)?.let { (from, to) ->
                    selection.select(from, to, snap)
                    // The toolbar closes after this callback returns: open it again afterwards.
                    scope.launch { selectionArea()?.let { showMenu(it) } }
                }
            },
        )
    }

    val touch = remember(tab.id) { TerminalTouchActions() }.apply {
        onTap = {
            if (selection.isActive || textToolbar.status == TextToolbarStatus.Shown) {
                selection.clear()
                hideMenu()
            } else {
                keyboardFocus.requestFocus()
                keyboardController?.show()
            }
        }
        onLongPress = { haptics.performHapticFeedback(HapticFeedbackType.LongPress) }
        onSelecting = { hideMenu() }
        onSelected = { selectionArea()?.let { showMenu(it) } }
        onBlankLongPress = { at -> showMenu(Rect(at, at + Offset(1f, 1f))) }
    }

    // A selection made on lines the remote has since rewritten (a resize, a
    // cleared scrollback, another screen) no longer points at its text. One that
    // output or a scroll moves takes its open menu along, or closes it once the
    // selection leaves the pane.
    LaunchedEffect(tab.id, selection, cell, paddingX) {
        var shownOver: Rect? = null
        combine(tab.snapshot, snapshotFlow { viewport.scrollBackPx }) { snap, _ -> snap }.collect { snap ->
            if (selection.isStale(snap)) {
                selection.clear()
                hideMenu()
            }
            if (!selection.isActive || textToolbar.status != TextToolbarStatus.Shown) {
                shownOver = null
                return@collect
            }
            val area = selectionArea()
            if (area != null && area.height > 0f) {
                if (shownOver != null && area != shownOver) showMenu(area)
                shownOver = area
            } else {
                hideMenu()
            }
        }
    }

    // Resize the grid (emulator + PTY) from the pane size, but only once it holds
    // still: the first size goes at once, later ones after RESIZE_SETTLE_MILLIS.
    // The pane size is read here and in the draw phase only, never in
    // composition, so a sliding keyboard does not recompose the screen per frame.
    LaunchedEffect(tab.id, cell, paddingX) {
        var settled = false
        snapshotFlow { viewport.paneSize }
            .filter { it.width > 0 && it.height > 0 }
            .map { gridFor(it, cell, paddingX) }
            .distinctUntilChanged()
            .collectLatest { (columns, rows) ->
                if (settled) delay(RESIZE_SETTLE_MILLIS)
                settled = true
                tab.resize(columns, rows)
            }
    }

    // imePadding shrinks the terminal above the soft keyboard (with adjustResize)
    // instead of the window panning up and hiding the input line.
    Column(
        modifier.fillMaxSize().background(TerminalBgColor).imePadding()
            .acceptDrops(enabled = { status.phase == TabPhase.CONNECTED }) { _, _, items -> dropped(items) },
    ) {
        if (pendingHostKey != null) {
            HostKeyPromptBar(
                fingerprint = pendingHostKey!!.info.fingerprintSha256,
                keyType = pendingHostKey!!.info.keyType,
                host = pendingHostKey!!.info.host,
                onAccept = { pendingHostKey!!.accept() },
                onReject = { pendingHostKey!!.reject() },
            )
            Hairline()
        }
        changedHostKey?.let { changed ->
            ChangedHostKeyBar(changed, onReplace = { scope.launch { tab.replaceHostKey() } })
            Hairline()
        }

        var scriptsOpen by remember(tab.id) { mutableStateOf(false) }
        var tunnelsOpen by remember(tab.id) { mutableStateOf(false) }
        var causeOpen by remember(tab.id) { mutableStateOf(false) }
        val canRunScripts = scripts.isNotEmpty() && status.phase == TabPhase.CONNECTED
        val cause = status.cause
        StatusStrip(
            status,
            watchedQuality(tab),
            resilience,
            onEnableLinger = { scope.launch { tab.enableLinger() } },
            onReconnect = { tab.reconnectNow() },
            causeOpen = causeOpen && cause != null,
            onToggleCause = if (cause != null) ({ causeOpen = !causeOpen; scriptsOpen = false; tunnelsOpen = false }) else null,
            scriptsOpen = scriptsOpen && canRunScripts,
            onToggleScripts = if (canRunScripts) ({ scriptsOpen = !scriptsOpen; tunnelsOpen = false; causeOpen = false }) else null,
            tunnels = tunnels,
            tunnelsOpen = tunnelsOpen,
            onToggleTunnels = { tunnelsOpen = !tunnelsOpen; scriptsOpen = false; causeOpen = false },
        )
        if (causeOpen && cause != null) {
            StatusDetailPanel(cause)
            Hairline()
        }
        if (scriptsOpen && canRunScripts) {
            ScriptsMenu(scripts) { script ->
                tab.runScript(script)
                scriptsOpen = false
            }
            Hairline()
        }
        if (tunnelsOpen && tunnels.isNotEmpty()) {
            TunnelsPanel(tunnels)
            Hairline()
        }
        pasteNotice?.let { notice ->
            PasteNoticeBar(notice, onDismiss = tab.paste::dismiss)
            Hairline()
        }

        Box(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .onSizeChanged { size -> viewport.paneSize = size }
                .onGloballyPositioned { pane.coordinates = it }
                .focusRequester(focusRequester)
                .focusable()
                .onPreviewKeyEvent { event ->
                    if (isPasteShortcut(event)) {
                        pasteClipboard()
                        true
                    } else {
                        handleKeyEvent(event, { send(it) }, { sendTyped(it) })
                    }
                }
                // Android: taps raise the keyboard and a long press selects. Ahead
                // of the scrollable, so a selection drag can claim its events first.
                .then(
                    if (isAndroidRuntime()) {
                        Modifier
                            .terminalTouch(tab.snapshot, viewport, selection, cell, paddingX, touch)
                            // What the tap does, for accessibility services (the clickable it replaces had it).
                            .semantics { onClick { touch.onTap(); true } }
                    } else {
                        Modifier
                    },
                )
                // Drag or wheel through the scrollback, or a full-screen app's own
                // history; new input returns to the bottom.
                .scrollable(
                    orientation = Orientation.Vertical,
                    state = rememberScrollableState { delta -> scrollPane(delta, cell.height) },
                )
                // Desktop: the click focuses the pane. No ripple: a Material
                // indication would break the flat, chrome-free terminal aesthetic.
                .then(
                    if (isAndroidRuntime()) {
                        Modifier
                    } else {
                        Modifier.clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                        ) { focusRequester.requestFocus() }
                    },
                ),
        ) {
            TerminalCanvas(
                snapshots = tab.snapshot,
                viewport = viewport,
                style = textStyle,
                cell = cell,
                paddingX = paddingX,
                showCursor = status.phase == TabPhase.CONNECTED,
                modifier = Modifier.fillMaxSize(),
                selection = selection,
            )
        }

        LaunchedEffect(tab.id) { focusRequester.requestFocus() }

        if (isAndroidRuntime()) {
            Hairline()
            // Derived, so only a visible/hidden flip recomposes, not every frame
            // of the keyboard animation.
            val ime = WindowInsets.ime
            val keyboardVisible by remember(ime, density) { derivedStateOf { ime.getBottom(density) > 0 } }
            AndroidInputBar(
                keyboardFocus = keyboardFocus,
                keyboardVisible = keyboardVisible,
                onToggleKeyboard = {
                    if (keyboardVisible) {
                        keyboardController?.hide()
                    } else {
                        keyboardFocus.requestFocus()
                        keyboardController?.show()
                    }
                },
                keys = keyBar,
                sticky = sticky,
                onKey = { key -> pressKey(key) },
                onConfigure = onConfigureKeyBar,
                softKeyboard = softKeyboard,
                onText = { text -> sendTyped(text) },
                onEnter = { send(TerminalKeys.special(TerminalKeys.SpecialKey.ENTER)) },
                onBackspace = { send(TerminalKeys.special(TerminalKeys.SpecialKey.BACKSPACE)) },
            )
        }
    }
}

/** Where the terminal pane sits, to place the floating toolbar; kept out of state so layout never recomposes. */
private class PaneCoordinates {
    var coordinates: LayoutCoordinates? = null
}

/**
 * Ctrl+Shift+V or Shift+Insert: paste, as in the usual terminals. Ctrl+V alone
 * stays the terminal's own key (^V), which shells and editors use.
 */
private fun isPasteShortcut(event: KeyEvent): Boolean {
    if (event.type != KeyEventType.KeyDown || event.isAltPressed || event.isMetaPressed) return false
    val k = event.key.keyCode
    return (event.isCtrlPressed && event.isShiftPressed && k == androidx.compose.ui.input.key.Key.V.keyCode) ||
        (event.isShiftPressed && !event.isCtrlPressed && k == androidx.compose.ui.input.key.Key.Insert.keyCode)
}

/** What pasting files on the line is doing, or why it could not; [onDismiss] closes it. */
@Composable
private fun PasteNoticeBar(notice: PasteNotice, onDismiss: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().background(TitanColors.Surface).padding(horizontal = TitanDimens.SpaceMd),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Caption(
            (if (notice.busy) "[-] " else if (notice.error) "[!] " else "") + notice.text,
            Modifier.weight(1f).padding(vertical = TitanDimens.SpaceXs),
            color = if (notice.error) TitanColors.Danger else TitanColors.Mute,
        )
        if (!notice.busy) GlyphButton("[x]", onClick = onDismiss, color = TitanColors.Mute)
    }
}

/** Translates a Compose key event into terminal bytes. Returns true when handled. */
private fun handleKeyEvent(
    event: KeyEvent,
    send: (ByteArray) -> Unit,
    sendTyped: (String) -> Unit,
): Boolean {
    if (event.type != KeyEventType.KeyDown) return false

    keyToSpecial(event)?.let { special ->
        send(TerminalKeys.special(special))
        return true
    }

    val codePoint = event.utf16CodePoint
    if (event.isCtrlPressed && codePoint != 0) {
        TerminalKeys.ctrl(codePoint.toChar())?.let { bytes ->
            send(bytes)
            return true
        }
    }

    if (codePoint != 0 && !event.isCtrlPressed && !event.isMetaPressed) {
        val text = codePointToString(codePoint)
        if (event.isAltPressed) send(TerminalKeys.alt(text)) else sendTyped(text)
        return true
    }
    return false
}

private fun keyToSpecial(event: KeyEvent): TerminalKeys.SpecialKey? {
    // Compare by keyCode name to stay platform-agnostic in common code.
    return when (event.key.keyCode) {
        androidx.compose.ui.input.key.Key.Enter.keyCode,
        androidx.compose.ui.input.key.Key.NumPadEnter.keyCode -> TerminalKeys.SpecialKey.ENTER
        androidx.compose.ui.input.key.Key.Backspace.keyCode -> TerminalKeys.SpecialKey.BACKSPACE
        androidx.compose.ui.input.key.Key.Tab.keyCode -> TerminalKeys.SpecialKey.TAB
        androidx.compose.ui.input.key.Key.Escape.keyCode -> TerminalKeys.SpecialKey.ESCAPE
        androidx.compose.ui.input.key.Key.Delete.keyCode -> TerminalKeys.SpecialKey.DELETE
        androidx.compose.ui.input.key.Key.DirectionUp.keyCode -> TerminalKeys.SpecialKey.UP
        androidx.compose.ui.input.key.Key.DirectionDown.keyCode -> TerminalKeys.SpecialKey.DOWN
        androidx.compose.ui.input.key.Key.DirectionLeft.keyCode -> TerminalKeys.SpecialKey.LEFT
        androidx.compose.ui.input.key.Key.DirectionRight.keyCode -> TerminalKeys.SpecialKey.RIGHT
        androidx.compose.ui.input.key.Key.MoveHome.keyCode -> TerminalKeys.SpecialKey.HOME
        androidx.compose.ui.input.key.Key.MoveEnd.keyCode -> TerminalKeys.SpecialKey.END
        androidx.compose.ui.input.key.Key.PageUp.keyCode -> TerminalKeys.SpecialKey.PAGE_UP
        androidx.compose.ui.input.key.Key.PageDown.keyCode -> TerminalKeys.SpecialKey.PAGE_DOWN
        else -> null
    }
}

private fun codePointToString(codePoint: Int): String =
    if (codePoint <= 0xFFFF) {
        codePoint.toChar().toString()
    } else {
        val v = codePoint - 0x10000
        charArrayOf((0xD800 + (v shr 10)).toChar(), (0xDC00 + (v and 0x3FF)).toChar()).concatToString()
    }

/**
 * A thin strip showing the tab's connection phase with a semantic marker/color,
 * the resilience level it really runs at, and below it any level-3 issue
 * ([[Diagnóstico cuando el nivel 3 no está disponible]]): why the tab degraded,
 * or the systemd warning with its fix. The notice can be dismissed; a new issue
 * shows again. While the tab reconnects, or once it is down, "reconectar" tries
 * again at once in the same tab. When the status has a technical cause behind
 * it, tapping its text unfolds it ([onToggleCause]); the text itself stays short.
 */
@Composable
private fun StatusStrip(
    status: io.github.danielperezmartinez.titanssh.terminal.TabStatus,
    quality: ConnectionQuality,
    resilience: ResilienceStatus,
    onEnableLinger: () -> Unit,
    onReconnect: () -> Unit,
    causeOpen: Boolean,
    onToggleCause: (() -> Unit)?,
    scriptsOpen: Boolean,
    onToggleScripts: (() -> Unit)?,
    tunnels: List<TunnelStatus>,
    tunnelsOpen: Boolean,
    onToggleTunnels: () -> Unit,
) {
    val (marker, color, label) = when (status.phase) {
        TabPhase.CONNECTING -> Triple("[-]", TitanColors.Warning, "Conectando…")
        TabPhase.CONNECTED -> Triple("[+]", TitanColors.Success, "Conectado")
        TabPhase.RECONNECTING -> Triple("[-]", TitanColors.Warning, "Reconectando…")
        TabPhase.PAUSED -> Triple("[-]", TitanColors.Mute, "En pausa")
        TabPhase.DISCONNECTED -> Triple("[x]", TitanColors.Danger, "Caída")
        TabPhase.FAILED -> Triple("[x]", TitanColors.Danger, "Fallo")
    }
    val connected = status.phase == TabPhase.CONNECTED
    val level = resilience.level?.takeIf { connected }?.let { levelLabel(it, resilience) }
    Row(
        Modifier
            .fillMaxWidth()
            .background(TitanColors.Canvas)
            .padding(horizontal = TitanDimens.SpaceMd, vertical = TitanDimens.SpaceXs),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (connected) {
            ConnectionQualityBar(quality)
        } else {
            Text(marker, fontFamily = MaterialTheme.typography.bodyLarge.fontFamily, color = color, fontSize = 13.sp)
        }
        Spacer(Modifier.width(TitanDimens.SpaceSm))
        val stateText = if (connected && quality.grade != QualityGrade.GOOD) quality.label else status.detail ?: label
        Text(
            stateText + (level?.let { " · $it" } ?: ""),
            style = MaterialTheme.typography.labelSmall,
            color = if (causeOpen) TitanColors.Accent else TitanColors.Mute,
            modifier = Modifier
                .weight(1f)
                .then(if (onToggleCause != null) Modifier.clickable(onClick = onToggleCause) else Modifier),
        )
        if (status.phase == TabPhase.RECONNECTING || status.phase == TabPhase.DISCONNECTED || status.phase == TabPhase.FAILED) {
            Text(
                "reconectar",
                style = MaterialTheme.typography.labelSmall,
                color = TitanColors.Accent,
                modifier = Modifier.clickable(onClick = onReconnect).padding(horizontal = TitanDimens.SpaceXs),
            )
        }
        if (tunnels.isNotEmpty()) {
            val active = tunnels.count { it.state == TunnelState.ACTIVE }
            val trouble = tunnels.any { it.state == TunnelState.FAILED || it.detail != null }
            // Other devices can reach one of the open tunnels.
            val exposed = tunnels.any { it.state == TunnelState.ACTIVE && it.tunnel.listensOnNetwork }
            Text(
                "[=] túneles $active/${tunnels.size}" + if (exposed) " · abiertos a la red" else "",
                style = MaterialTheme.typography.labelSmall,
                color = when {
                    tunnelsOpen -> TitanColors.Accent
                    trouble || exposed -> TitanColors.Warning
                    else -> TitanColors.Body
                },
                modifier = Modifier.clickable(onClick = onToggleTunnels).padding(horizontal = TitanDimens.SpaceXs),
            )
        }
        if (onToggleScripts != null) {
            Text(
                "[>] scripts",
                style = MaterialTheme.typography.labelSmall,
                color = if (scriptsOpen) TitanColors.Accent else TitanColors.Body,
                modifier = Modifier.clickable(onClick = onToggleScripts).padding(horizontal = TitanDimens.SpaceXs),
            )
        }
    }
    val issue = resilience.issue ?: return
    var dismissed by remember(issue) { mutableStateOf(false) }
    if (dismissed) return
    Row(
        Modifier
            .fillMaxWidth()
            .background(TitanColors.Canvas)
            .padding(start = TitanDimens.SpaceMd, end = TitanDimens.SpaceSm, bottom = TitanDimens.SpaceXs),
        verticalAlignment = Alignment.Top,
    ) {
        // A degraded or threatened session is a real session state: warning.
        Text("[-]", fontFamily = MaterialTheme.typography.bodyLarge.fontFamily, color = TitanColors.Warning, fontSize = 13.sp)
        Spacer(Modifier.width(TitanDimens.SpaceSm))
        Column(Modifier.weight(1f)) {
            Text(AgentDiagnostics.describe(issue), style = MaterialTheme.typography.labelSmall, color = TitanColors.Mute)
            if (issue.code == AgentDiagnostics.E_SYSTEMD_KILL) {
                Text(
                    "activar linger",
                    style = MaterialTheme.typography.labelSmall,
                    color = TitanColors.Accent,
                    modifier = Modifier.clickable(onClick = onEnableLinger).padding(vertical = TitanDimens.SpaceXs),
                )
                resilience.lingerError?.let { error ->
                    Text(
                        "No se pudo activar: $error. Quien administre el destino puede hacerlo con " +
                            "sudo loginctl enable-linger <usuario>.",
                        style = MaterialTheme.typography.labelSmall,
                        color = TitanColors.Mute,
                    )
                }
            }
        }
        Text(
            "[x]",
            style = MaterialTheme.typography.labelSmall,
            color = TitanColors.Mute,
            modifier = Modifier.clickable { dismissed = true }.padding(horizontal = TitanDimens.SpaceXs),
        )
    }
}

/**
 * The tab's scripts menu: the session's on-demand scripts, then the library's.
 * Picking one sends it to the terminal.
 */
@Composable
private fun ScriptsMenu(scripts: List<SessionScript>, onRun: (SessionScript) -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .heightIn(max = 240.dp)
            .background(TitanColors.Canvas)
            .verticalScroll(rememberScrollState())
            .padding(horizontal = TitanDimens.SpaceMd),
    ) {
        scripts.forEach { script ->
            val fromLibrary = script.libraryScriptId != null
            ListRow(
                marker = "[>]",
                title = script.label.ifBlank { "(sin nombre)" },
                subtitle = (if (fromLibrary) "biblioteca · " else "") + script.body.lineSequence().firstOrNull().orEmpty().take(60),
                onClick = { onRun(script) },
                markerColor = TitanColors.Accent,
            )
        }
    }
}

/**
 * The tab's tunnels ([[Ejecutar los túneles de las sesiones]]): each one's
 * state and, for a failed one or a failed connection through it, the reason.
 */
@Composable
private fun TunnelsPanel(tunnels: List<TunnelStatus>) {
    Column(
        Modifier
            .fillMaxWidth()
            .heightIn(max = 240.dp)
            .background(TitanColors.Canvas)
            .verticalScroll(rememberScrollState())
            .padding(horizontal = TitanDimens.SpaceMd),
    ) {
        tunnels.forEach { status ->
            val t = status.tunnel
            val (marker, color, state) = when (status.state) {
                TunnelState.ACTIVE ->
                    if (status.detail == null) Triple("[+]", TitanColors.Success, "activo")
                    else Triple("[-]", TitanColors.Warning, "activo")
                TunnelState.WAITING -> Triple("[-]", TitanColors.Mute, "esperando la conexión")
                TunnelState.FAILED -> Triple("[x]", TitanColors.Danger, "no se abrió")
            }
            ListRow(
                marker = marker,
                title = t.label.ifBlank { tunnelSummary(t) },
                subtitle = listOfNotNull(
                    tunnelSummary(t),
                    state,
                    tunnelExposure(t).takeIf { status.state == TunnelState.ACTIVE },
                    status.detail,
                ).joinToString("  ·  "),
                markerColor = color,
            )
        }
    }
}

/** How the strip names the level a tab really runs at. */
private fun levelLabel(level: EffectiveLevel, resilience: ResilienceStatus): String = when (level) {
    EffectiveLevel.AGENT -> "nivel 3 · agente"
    EffectiveLevel.MULTIPLEXER ->
        "nivel 2 · " + if (resilience.multiplexer == TerminalMultiplexer.Kind.SCREEN) "screen" else "tmux"
    EffectiveLevel.BASE -> "nivel 1"
}

/** Inline first-contact host-key confirmation bar (TOFU, ADR-0005). */
@Composable
internal fun HostKeyPromptBar(
    fingerprint: String,
    keyType: String,
    host: String,
    onAccept: () -> Unit,
    onReject: () -> Unit,
) {
    Column(
        Modifier
            .fillMaxWidth()
            .background(TitanColors.Surface)
            .padding(TitanDimens.SpaceMd),
    ) {
        Text(
            "[?] Clave de host nueva para $host",
            style = MaterialTheme.typography.bodyLarge,
            color = TitanColors.Ink,
        )
        Spacer(Modifier.height(TitanDimens.SpaceXs))
        Caption("$keyType  ·  $fingerprint")
        Spacer(Modifier.height(TitanDimens.SpaceSm))
        Row(horizontalArrangement = Arrangement.spacedBy(TitanDimens.SpaceSm)) {
            TitanButton("[ok] Confiar", onClick = onAccept, kind = ButtonKind.PRIMARY)
            TitanButton("[x] Rechazar", onClick = onReject, kind = ButtonKind.DANGER)
        }
    }
}

/**
 * Alarm for a host key that differs from the trusted ones (ADR-0005): the
 * connection is already blocked. Replacing the stored key takes two steps, so
 * it is never a reflex tap like the first-contact [HostKeyPromptBar].
 */
@Composable
internal fun ChangedHostKeyBar(changed: ChangedHostKey, onReplace: () -> Unit) {
    var confirming by remember(changed) { mutableStateOf(false) }
    val presented = changed.presented
    Column(
        Modifier
            .fillMaxWidth()
            .background(TitanColors.Surface)
            .padding(TitanDimens.SpaceMd),
    ) {
        Text(
            "[!] La clave de ${presented.host}:${presented.port} ha cambiado",
            style = MaterialTheme.typography.bodyLarge,
            color = TitanColors.Danger,
        )
        Spacer(Modifier.height(TitanDimens.SpaceXs))
        Caption(
            "Alguien podría estar haciéndose pasar por el servidor. Si no sabes por qué ha cambiado " +
                "(una reinstalación, una clave nueva), no te conectes y compruébalo con quien lo administra.",
            color = TitanColors.Body,
        )
        Spacer(Modifier.height(TitanDimens.SpaceXs))
        changed.stored.forEach { Caption("Guardada: ${it.keyType}  ·  ${it.fingerprintSha256}") }
        Caption("Recibida: ${presented.keyType}  ·  ${presented.fingerprintSha256}")
        Spacer(Modifier.height(TitanDimens.SpaceSm))
        if (!confirming) {
            TitanButton("[!] Sustituir la clave guardada", onClick = { confirming = true }, kind = ButtonKind.DANGER)
        } else {
            Caption("La clave recibida pasará a ser la de confianza para este host.", color = TitanColors.Warning)
            Spacer(Modifier.height(TitanDimens.SpaceXs))
            Row(horizontalArrangement = Arrangement.spacedBy(TitanDimens.SpaceSm)) {
                TitanButton("[!] Sí, sustituirla", onClick = onReplace, kind = ButtonKind.DANGER)
                TitanButton("[x] Cancelar", onClick = { confirming = false })
            }
        }
    }
}

/**
 * Android input bar: the user's key bar ([KeyBarRow]) plus a hidden capture
 * field that raises the soft keyboard and forwards typed characters
 * (best-effort; verified path is physical keys + the bar's buttons).
 */
@Composable
private fun AndroidInputBar(
    keyboardFocus: FocusRequester,
    keyboardVisible: Boolean,
    onToggleKeyboard: () -> Unit,
    keys: List<KeyBarKey>,
    sticky: Int,
    onKey: (KeyBarKey) -> Unit,
    onConfigure: () -> Unit,
    softKeyboard: SoftKeyboardSettings,
    onText: (String) -> Unit,
    onEnter: () -> Unit,
    onBackspace: () -> Unit,
) {
    Column(Modifier.fillMaxWidth().background(TitanColors.Canvas)) {
        KeyBarRow(
            keys = keys,
            inTerminal = true,
            sticky = sticky,
            onKey = onKey,
            onConfigure = onConfigure,
            keyboardVisible = keyboardVisible,
            onToggleKeyboard = onToggleKeyboard,
            suggestions = softKeyboard.suggestions,
            onToggleSuggestions = softKeyboard.onToggle.takeIf { softKeyboard.showToggle },
        )
        SoftKeyboardCapture(
            focusRequester = keyboardFocus,
            suggestions = softKeyboard.suggestions,
            onText = onText,
            onEnter = onEnter,
            onBackspace = onBackspace,
        )
    }
}

/**
 * What [SoftKeyboardCapture] sends for each change of its field: every change
 * is compared with the text the field held before it, so the keyboard's own
 * edits (a composing word replaced, a suggestion picked) become backspaces and
 * the new characters.
 *
 * The field is not reset on every key: key events that arrive before the next
 * recomposition each build on the text of the previous one, not on the reset
 * value, and diffing them against the reset value sent every earlier character
 * again (fast typing came out as "eececho"). Nor is it reset while the user
 * types: replacing the field's text restarts the keyboard's input connection,
 * and a key already on its way to the old one is dropped (a fast line lost
 * its 65th letter). After a line break or a long line it is reset once the
 * keyboard goes [quiet][Edit.reset]; only a deleted anchor resets it at once
 * ([Edit.resetNow]), or the next backspace would change nothing. A change
 * built on the text from just before a reset is diffed against that text.
 */
internal class SoftKeyboardEdits {
    /**
     * Backspaces to send, then the [added] text. [reset]: put the field back
     * to [empty] once the keyboard is quiet; [resetNow]: right away.
     */
    data class Edit(val backspaces: Int, val added: String, val reset: Boolean, val resetNow: Boolean = false)

    /** Zero-width anchor, so a backspace on an "empty" field still changes it. */
    private val anchor = "​"
    val empty = TextFieldValue(anchor, TextRange(anchor.length))

    private var shown = anchor
    private var beforeReset: String? = null

    fun change(text: String): Edit {
        val (backspaces, added) = listOfNotNull(shown, beforeReset)
            .map { base -> diff(base, text) }
            .minBy { (backspaces, added) -> backspaces + added.length }
        val resetNow = !text.startsWith(anchor)
        val reset = resetNow || text.length > MAX_KEPT || text.any { it == '\n' || it == '\r' }
        beforeReset = null
        shown = text
        if (resetNow) reset()
        return Edit(backspaces, added.replace(anchor, ""), reset, resetNow)
    }

    /** The field was put back to [empty]. */
    fun reset() {
        beforeReset = shown
        shown = anchor
    }

    private fun diff(base: String, text: String): Pair<Int, String> {
        val common = base.commonPrefixWith(text).length
        return (base.length - common) to text.substring(common)
    }

    private companion object {
        const val MAX_KEPT = 64
    }
}

/**
 * How the system keyboard behaves over the terminal and the mouse pad
 * (Ajustes → Teclado del móvil): whether it offers [suggestions], and whether
 * the key bar shows `[abc]` ([showToggle]) to flip them with [onToggle].
 */
data class SoftKeyboardSettings(
    val suggestions: Boolean = false,
    val showToggle: Boolean = false,
    val onToggle: () -> Unit = {},
)

/**
 * A near-invisible text field that raises the Android soft keyboard and forwards
 * typed characters (see [SoftKeyboardEdits]). The keyboard offers [suggestions]
 * or not, and never learns what is typed ([SoftKeyboardIme]). It complements
 * the accessory bar and is only mounted on Android.
 */
@Composable
internal fun SoftKeyboardCapture(
    focusRequester: FocusRequester,
    suggestions: Boolean,
    onText: (String) -> Unit,
    onEnter: () -> Unit,
    onBackspace: () -> Unit,
) {
    val edits = remember { SoftKeyboardEdits() }
    var value by remember { mutableStateOf(edits.empty) }
    // Bumped by every change that leaves a reset due, so the reset waits until
    // the keyboard has been quiet for a moment (see SoftKeyboardEdits).
    var pendingReset by remember { mutableStateOf(0) }
    LaunchedEffect(pendingReset) {
        if (pendingReset == 0) return@LaunchedEffect
        delay(SOFT_KEYBOARD_RESET_IDLE_MILLIS)
        edits.reset()
        value = edits.empty
        pendingReset = 0
    }
    SoftKeyboardIme(suggestions) {
        BasicTextField(
            value = value,
            onValueChange = { new ->
                val edit = edits.change(new.text)
                repeat(edit.backspaces) { onBackspace() }
                // Multi-line field, so the IME shows a real return key (↵): a
                // newline in the added text is an Enter, and the keyboard stays up.
                // Text longer than a key press may come from the IME clipboard,
                // so it is filtered like any other paste.
                val buf = StringBuilder()
                TerminalKeys.pastedText(edit.added).forEach { ch ->
                    if (ch == '\n' || ch == '\r') {
                        if (buf.isNotEmpty()) {
                            onText(buf.toString())
                            buf.clear()
                        }
                        onEnter()
                    } else {
                        buf.append(ch)
                    }
                }
                if (buf.isNotEmpty()) onText(buf.toString())
                value = if (edit.resetNow) edits.empty else new
                pendingReset = if (edit.reset && !edit.resetNow) pendingReset + 1 else 0
            },
            singleLine = false,
            keyboardOptions = KeyboardOptions(autoCorrectEnabled = suggestions),
            cursorBrush = androidx.compose.ui.graphics.SolidColor(Color.Transparent),
            modifier = Modifier
                .size(1.dp)
                .focusRequester(focusRequester)
                .onPreviewKeyEvent { event ->
                    // Enter arrives as a '\n' via onValueChange (kept multi-line);
                    // here we only need the hardware Backspace fallback.
                    if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                    when (event.key.keyCode) {
                        androidx.compose.ui.input.key.Key.Backspace.keyCode -> { onBackspace(); true }
                        else -> false
                    }
                },
        )
    }
}

/** How long the keyboard must be quiet before [SoftKeyboardCapture] empties its field. */
private const val SOFT_KEYBOARD_RESET_IDLE_MILLIS = 800L
