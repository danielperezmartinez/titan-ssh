package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import io.github.danielperezmartinez.titanssh.config.PublishedApp
import io.github.danielperezmartinez.titanssh.theme.TitanColors
import io.github.danielperezmartinez.titanssh.theme.TitanDimens
import io.github.danielperezmartinez.titanssh.terminal.AppsCodec
import io.github.danielperezmartinez.titanssh.terminal.AppsFrame
import io.github.danielperezmartinez.titanssh.terminal.hideOnHost
import io.github.danielperezmartinez.titanssh.terminal.appMatches
import io.github.danielperezmartinez.titanssh.terminal.openAppWindow
import io.github.danielperezmartinez.titanssh.terminal.RemoteApps
import io.github.danielperezmartinez.titanssh.terminal.SessionTab
import io.github.danielperezmartinez.titanssh.terminal.TabPhase
import kotlinx.coroutines.launch

/**
 * The pane of a remote apps tab (ADR-0034). The apps' windows are windows of
 * their own on the desktop; this pane says how the session is, opens the
 * published apps, and picks which of the destination's apps it publishes
 * ([published], saved in the session through [onPublish]). On a phone the
 * windows open from here, each as an app of its own ([remoteAppOpener]).
 */
@Composable
fun AppsView(
    tab: SessionTab,
    apps: RemoteApps,
    published: List<PublishedApp>,
    onPublish: (List<PublishedApp>) -> Unit,
    modifier: Modifier = Modifier,
) {
    val status by tab.status.collectAsState()
    val windows by apps.windows.collectAsState()
    val catalog by apps.catalog.collectAsState()
    val notice by apps.notice.collectAsState()
    val ready by apps.ready.collectAsState()
    val shownOnHost by apps.shownOnHost.collectAsState()
    val pendingHostKey by tab.pendingHostKey.collectAsState()
    val changedHostKey by tab.changedHostKey.collectAsState()
    var filter by remember { mutableStateOf("") }
    var picking by remember { mutableStateOf(false) }
    val connected = status.phase == TabPhase.CONNECTED
    val opener = remoteAppOpener()
    val scope = rememberCoroutineScope()

    fun publish(list: List<PublishedApp>) {
        onPublish(list)
        tab.publishApps(list)
    }

    Column(modifier.background(TitanColors.Canvas)) {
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
        Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(bodyPadding())) {
            val (marker, color, label) = when (status.phase) {
                TabPhase.CONNECTED -> Triple("[+]", TitanColors.Success, if (opener == null) "Conectado: las ventanas de las apps se abren aparte" else "Conectado: toca una ventana para abrirla")
                TabPhase.CONNECTING -> Triple("[-]", TitanColors.Warning, "Conectando…")
                TabPhase.RECONNECTING -> Triple("[-]", TitanColors.Warning, "Reconectando… Las ventanas muestran la última imagen.")
                TabPhase.PAUSED -> Triple("[-]", TitanColors.Mute, "En pausa")
                TabPhase.DISCONNECTED -> Triple("[x]", TitanColors.Danger, status.detail ?: "Caída")
                else -> Triple("[x]", TitanColors.Danger, status.detail ?: "Fallo")
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(marker, style = MaterialTheme.typography.bodyLarge, color = color)
                Spacer(Modifier.width(TitanDimens.SpaceSm))
                Text(label, style = MaterialTheme.typography.bodyMedium, color = TitanColors.Body, modifier = Modifier.weight(1f))
                if (status.phase == TabPhase.RECONNECTING || status.phase == TabPhase.DISCONNECTED || status.phase == TabPhase.FAILED) {
                    Text(
                        "reconectar",
                        style = MaterialTheme.typography.labelSmall,
                        color = TitanColors.Accent,
                        modifier = Modifier.clickable { tab.reconnectNow() }.padding(horizontal = TitanDimens.SpaceXs),
                    )
                }
            }
            notice?.let { text ->
                Spacer(Modifier.height(TitanDimens.SpaceSm))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("[!]", style = MaterialTheme.typography.bodyLarge, color = TitanColors.Warning)
                    Spacer(Modifier.width(TitanDimens.SpaceSm))
                    Text(text, style = MaterialTheme.typography.bodySmall, color = TitanColors.Warning, modifier = Modifier.weight(1f))
                    Text(
                        "[x]",
                        style = MaterialTheme.typography.bodyLarge,
                        color = TitanColors.Mute,
                        modifier = Modifier.clickable { apps.dismissNotice() }.padding(horizontal = TitanDimens.SpaceXs),
                    )
                }
            }

            // On the desktop, each app is hidden on the host or seen in both places (ADR-0037).
            val canHide = opener == null && ready.let { it == null || it.version >= AppsCodec.HIDE_VERSION }
            SectionHeader("Apps publicadas")
            if (published.isEmpty()) {
                Caption("Ninguna todavía: elige abajo qué apps del destino quieres usar desde aquí.")
            }
            for (app in published) {
                val open = windows.count { appMatches(app.id, catalog, it.appId) }
                Row(
                    Modifier.fillMaxWidth().padding(vertical = TitanDimens.SpaceXs),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(TitanDimens.SpaceSm),
                ) {
                    Text(app.name, style = MaterialTheme.typography.bodyLarge, color = TitanColors.Ink, modifier = Modifier.weight(1f))
                    Text(
                        when (open) {
                            0 -> "sin ventanas"
                            1 -> "1 ventana"
                            else -> "$open ventanas"
                        },
                        style = MaterialTheme.typography.labelSmall,
                        color = TitanColors.Mute,
                    )
                    TitanButton(
                        if (opener != null && open > 0) "otra" else "abrir",
                        onClick = {
                            if (opener == null) {
                                tab.sendInput(AppsFrame.Launch(app.id))
                            } else {
                                scope.launch { tab.openAppWindow(app.id, another = open > 0)?.let { opener.open(tab, it) } }
                            }
                        },
                        enabled = connected,
                    )
                }
                if (canHide) {
                    TitanSegmented(
                        "En el monitor del destino",
                        listOf(true, false),
                        app.hidden && !shownOnHost,
                        { tab.hideOnHost(app.id, it) },
                        optionLabel = { if (it) "oculta" else "visible" },
                    )
                    Spacer(Modifier.height(TitanDimens.SpaceSm))
                }
                if (opener != null) {
                    for (w in windows.filter { it.parentKey == null && appMatches(app.id, catalog, it.appId) }) {
                        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                "[>] " + w.title.ifBlank { app.name },
                                style = MaterialTheme.typography.bodyMedium,
                                color = if (w.surface != null) TitanColors.Accent else TitanColors.Mute,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier
                                    .weight(1f)
                                    .clickable(enabled = w.surface != null) { opener.open(tab, w) }
                                    .padding(vertical = TitanDimens.SpaceSm),
                            )
                            GlyphButton("[x]", onClick = { apps.numberOf(w.key)?.let { tab.sendInput(AppsFrame.Close(it)) } }, color = TitanColors.Mute)
                        }
                    }
                    Text(
                        "[+] acceso directo en el inicio",
                        style = MaterialTheme.typography.labelSmall,
                        color = TitanColors.Mute,
                        modifier = Modifier
                            .clickable { opener.pin(tab, app, catalog?.firstOrNull { it.id == app.id }) }
                            .padding(vertical = TitanDimens.SpaceSm),
                    )
                }
            }
            Caption(
                "«abrir» arranca la app en el destino; si ya está abierta allí, sus ventanas ya están aquí. " +
                    "Es la misma instancia: lo que hagas en un sitio se ve en el otro." +
                    if (opener != null) " Al abrirla aquí, su ventana en el destino toma el tamaño del móvil; [x] la cierra allí." else "",
            )

            if (canHide && published.any { it.hidden }) {
                Caption(
                    if (shownOnHost) {
                        "Con el atajo del destino se han traído todas las ventanas a su monitor. " +
                            "Vuelven a ocultarse con el mismo atajo o eligiendo aquí «oculta»."
                    } else {
                        "Ctrl+Alt+Mayús+H cambia entre oculta y visible: en una ventana de aquí, solo su app; " +
                            "en el teclado del destino, todas las ocultas. Al cerrar la sesión vuelven a su monitor."
                    },
                )
            }

            SectionHeader("Apps del destino")
            val list = catalog
            when {
                list == null -> Caption(if (connected) "Leyendo las apps del destino…" else "Se leen al conectar.")
                !picking -> TitanButton("elegir apps…", onClick = { picking = true })
                else -> {
                    TitanTextField("Buscar", filter, { filter = it }, placeholder = "konsole, obsidian…")
                    Spacer(Modifier.height(TitanDimens.SpaceXs))
                    val ids = published.map { it.id }.toSet()
                    val shown = list.filter {
                        filter.isBlank() || it.name.contains(filter, ignoreCase = true) || it.id.contains(filter, ignoreCase = true)
                    }
                    for (app in shown) {
                        TitanCheck("${app.name}  ·  ${app.id}", app.id in ids) { on ->
                            publish(if (on) published + PublishedApp(app.id, app.name) else published.filterNot { it.id == app.id })
                        }
                    }
                    if (shown.isEmpty()) Caption("Ninguna app coincide.")
                    Spacer(Modifier.height(TitanDimens.SpaceSm))
                    TitanButton("hecho", onClick = { picking = false })
                }
            }
            Spacer(Modifier.height(TitanDimens.SpaceSection))
        }
    }
}
