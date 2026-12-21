package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEvent
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import io.github.danielperezmartinez.titanssh.config.ClipboardMode
import io.github.danielperezmartinez.titanssh.sftp.SftpPaths
import io.github.danielperezmartinez.titanssh.terminal.AgentFrame
import io.github.danielperezmartinez.titanssh.terminal.AppsCodec
import io.github.danielperezmartinez.titanssh.terminal.InputKeys
import io.github.danielperezmartinez.titanssh.terminal.MousepadTyping
import io.github.danielperezmartinez.titanssh.terminal.LocalClip
import io.github.danielperezmartinez.titanssh.terminal.RemoteClipboard
import io.github.danielperezmartinez.titanssh.terminal.isAndroidRuntime
import io.github.danielperezmartinez.titanssh.theme.TitanColors
import io.github.danielperezmartinez.titanssh.theme.TitanDimens
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** The PNG [png] as an image of at most [maxSide] pixels a side, or null if it is not one. */
internal expect fun decodeThumbnail(png: ByteArray, maxSide: Int): ImageBitmap?

/** What this device is called in the clipboard panel's buttons. */
internal fun thisDevice(): String = if (isAndroidRuntime()) "este móvil" else "este PC"

/**
 * The clipboard panel's keys in a remote window (ADR-0038): Ctrl+Alt+Shift+C opens
 * and closes the panel, Ctrl+Alt+Shift+V sends this clipboard to the host and pastes
 * it there. Ctrl+Alt is this app's, as Ctrl+Alt+Enter and Ctrl+Alt+Shift+H; the
 * terminals of the host keep Ctrl+Shift+C and Ctrl+Shift+V.
 */
internal class ClipboardKeys {
    // Until another key goes down, what the platform types is this one's.
    private var held: Key? = null

    /** Whether [event] is one of the keys, which then does [onPanel] or [onSendAndPaste]. */
    fun takes(event: KeyEvent, onPanel: () -> Unit, onSendAndPaste: () -> Unit): Boolean {
        if (event.type == KeyEventType.KeyDown) {
            val ours = event.isCtrlPressed && event.isAltPressed && event.isShiftPressed &&
                (event.key == Key.C || event.key == Key.V)
            // It repeats while held.
            if (ours && held != event.key) {
                if (event.key == Key.C) onPanel() else onSendAndPaste()
            }
            held = if (ours) event.key else null
            return ours
        }
        val mine = held != null
        if (event.type == KeyEventType.KeyUp && event.key == held) held = null
        return mine
    }
}

/**
 * The clipboard panel of a session that shares it (ADR-0038): what each side
 * holds, this device's as the start of its text or a thumbnail of its image,
 * the host's as its kind and size only, and the buttons to send this one to
 * the host or bring the host's here. [onSendAndPaste], where the view can type
 * on the host, also pastes it there.
 */
@Composable
fun ClipboardPanel(
    clip: RemoteClipboard,
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
    onSendAndPaste: (() -> Unit)? = null,
) {
    val host by clip.host.collectAsState()
    val transfer by clip.transfer.collectAsState()
    val active by clip.active.collectAsState()
    val scope = rememberCoroutineScope()
    var local by remember { mutableStateOf<LocalClip?>(null) }
    var thumbnail by remember { mutableStateOf<ImageBitmap?>(null) }
    var read by remember { mutableStateOf(false) }
    var sent by remember { mutableStateOf<String?>(null) }
    // This clipboard is read again when something else is copied here.
    LaunchedEffect(clip) {
        var stamp: String? = "-"
        while (true) {
            val now = clip.localStamp()
            if (now != stamp) {
                stamp = now
                val preview = clip.localPreview()
                local = preview
                thumbnail = preview?.png?.let { png -> withContext(Dispatchers.Default) { decodeThumbnail(png, THUMBNAIL) } }
                read = true
                if (sent != null && sent != now) sent = null
            }
            delay(POLL_MILLIS)
        }
    }
    val desktop = !isAndroidRuntime()
    Column(
        modifier
            .background(TitanColors.SurfaceElevated, RoundedCornerShape(TitanDimens.RadiusSm))
            .border(TitanDimens.Hairline, TitanColors.HairlineStrong, RoundedCornerShape(TitanDimens.RadiusSm))
            .padding(TitanDimens.SpaceMd),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                "Portapapeles · " + when (clip.mode) {
                    ClipboardMode.AUTO -> "automático"
                    ClipboardMode.MANUAL -> "manual"
                    ClipboardMode.OFF -> "desactivado"
                },
                style = MaterialTheme.typography.bodyLarge,
                color = TitanColors.Ink,
                modifier = Modifier.weight(1f),
            )
            GlyphButton("[x]", onClick = onClose, color = TitanColors.Body)
        }
        if (!active) {
            Caption("El destino no comparte el portapapeles ahora: espera a que conecte o actualiza su agente.")
        } else if (clip.mode == ClipboardMode.AUTO) {
            Caption("Lo que copias en el destino llega solo, y Ctrl+V allí pega lo de ${thisDevice()}.")
        }

        SectionHeader("En ${thisDevice()}")
        val l = local
        when {
            !read -> Caption("Leyendo…")
            l == null -> Caption("No hay nada copiado.")
            thumbnail != null -> {
                Box(
                    Modifier.fillMaxWidth().heightIn(max = PREVIEW_HEIGHT)
                        .border(TitanDimens.Hairline, TitanColors.Stone, RoundedCornerShape(TitanDimens.RadiusSm))
                        .padding(TitanDimens.SpaceXs),
                    contentAlignment = Alignment.Center,
                ) {
                    Image(thumbnail!!, contentDescription = "Imagen copiada", contentScale = ContentScale.Fit)
                }
                Caption("Imagen · ${SftpPaths.formatSize(l.png!!.size.toLong())}")
            }
            l.tooBig -> Caption("Una imagen demasiado grande para enviarla (máximo 32 MB en PNG).")
            l.text != null -> {
                Text(
                    l.text,
                    style = MaterialTheme.typography.bodyMedium,
                    color = TitanColors.Body,
                    maxLines = 6,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.fillMaxWidth()
                        .border(TitanDimens.Hairline, TitanColors.Stone, RoundedCornerShape(TitanDimens.RadiusSm))
                        .padding(TitanDimens.SpaceSm),
                )
                Caption("Texto · ${l.textLength} caracteres")
            }
            else -> Caption("Lo copiado no es texto ni una imagen.")
        }
        Spacer(Modifier.height(TitanDimens.SpaceSm))
        Row(horizontalArrangement = Arrangement.spacedBy(TitanDimens.SpaceSm), verticalAlignment = Alignment.CenterVertically) {
            val canSend = active && l != null && (l.text != null || l.png != null)
            TitanButton(
                "Pegar en el host",
                onClick = {
                    scope.launch {
                        sent = if (clip.sendToHost()) l?.stamp else null
                    }
                },
                kind = ButtonKind.PRIMARY,
                enabled = canSend,
            )
            if (onSendAndPaste != null) {
                TitanButton("Enviar y pegar", onClick = onSendAndPaste, enabled = canSend)
            }
        }
        val up = transfer?.takeIf { it.toHost }
        when {
            up != null -> Caption("Enviando… ${percent(up.done, up.total)}")
            sent != null && sent == l?.stamp -> Caption("Listo: Ctrl+V en el destino lo pega.")
            desktop && onSendAndPaste != null -> Caption("Ctrl+Alt+Mayús+V envía y pega sin abrir el panel.")
        }

        Spacer(Modifier.height(TitanDimens.SpaceSm))
        SectionHeader("En el destino")
        val h = host
        when {
            h == null -> Caption(
                "Nada nuevo copiado en el destino. Lo que envías desde ${thisDevice()} pasa a ser lo suyo.",
            )
            else -> Caption(
                (if (h.kind == AppsCodec.CLIP_IMAGE) "Imagen" else "Texto") + " · ${SftpPaths.formatSize(h.size)}" +
                    if (h.here) " · ya está en ${thisDevice()}" else "",
                color = TitanColors.Body,
            )
        }
        Spacer(Modifier.height(TitanDimens.SpaceSm))
        val down = transfer?.takeIf { !it.toHost }
        TitanButton(
            "Traer a ${thisDevice()}",
            onClick = clip::bring,
            enabled = active && h != null && down == null,
            kind = if (clip.mode == ClipboardMode.MANUAL) ButtonKind.PRIMARY else ButtonKind.SECONDARY,
        )
        if (down != null) Caption("Trayendo… ${percent(down.done, down.total)}")
        if (desktop) {
            Spacer(Modifier.height(TitanDimens.SpaceSm))
            Caption("Ctrl+Alt+Mayús+C abre y cierra este panel.")
        }
        Spacer(Modifier.width(PANEL_WIDTH))
    }
}

/** Sends this clipboard to the host and pastes it with Ctrl+V where the host's keys go. */
internal suspend fun sendAndPaste(clip: RemoteClipboard, send: (AgentFrame) -> Unit) {
    if (!clip.sendToHost()) return
    // The host's clipboard is the client's once the agent takes the offer, which it does before the keys.
    delay(PASTE_AFTER_OFFER_MILLIS)
    MousepadTyping.typed("v", InputKeys.MOD_CTRL).forEach(send)
}

private const val PASTE_AFTER_OFFER_MILLIS = 150L

private fun percent(done: Long, total: Long): String = if (total <= 0) "" else "${done * 100 / total} %"

private const val POLL_MILLIS = 700L
private const val THUMBNAIL = 640
private val PREVIEW_HEIGHT = TitanDimens.TouchTarget * 4
private val PANEL_WIDTH = TitanDimens.TouchTarget * 7
