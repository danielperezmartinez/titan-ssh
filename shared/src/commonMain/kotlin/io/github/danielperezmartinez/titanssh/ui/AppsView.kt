package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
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
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import io.github.danielperezmartinez.titanssh.config.PublishedApp
import io.github.danielperezmartinez.titanssh.theme.TitanColors
import io.github.danielperezmartinez.titanssh.theme.TitanDimens
import io.github.danielperezmartinez.titanssh.terminal.AppsFrame
import io.github.danielperezmartinez.titanssh.terminal.RemoteApps
import io.github.danielperezmartinez.titanssh.terminal.RemoteCatalogApp
import io.github.danielperezmartinez.titanssh.terminal.SessionTab
import io.github.danielperezmartinez.titanssh.terminal.TabPhase

/**
 * The pane of a remote apps tab (ADR-0034). The apps' windows are windows of
 * their own on the desktop; this pane says how the session is, opens the
 * published apps, and picks which of the destination's apps it publishes
 * ([published], saved in the session through [onPublish]).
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
    var filter by remember { mutableStateOf("") }
    var picking by remember { mutableStateOf(false) }
    val connected = status.phase == TabPhase.CONNECTED

    fun publish(list: List<PublishedApp>) {
        onPublish(list)
        tab.publishApps(list.map { it.id })
    }

    Column(modifier.background(TitanColors.Canvas).verticalScroll(rememberScrollState()).padding(bodyPadding())) {
        val (marker, color, label) = when (status.phase) {
            TabPhase.CONNECTED -> Triple("[+]", TitanColors.Success, "Conectado: las ventanas de las apps se abren aparte")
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

        SectionHeader("Apps publicadas")
        if (published.isEmpty()) {
            Caption("Ninguna todavía: elige abajo qué apps del destino quieres usar desde aquí.")
        }
        for (app in published) {
            val open = windows.count { matches(app.id, catalog, it.appId) }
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
                TitanButton("abrir", onClick = { tab.sendInput(AppsFrame.Launch(app.id)) }, enabled = connected)
            }
        }
        Caption(
            "«abrir» arranca la app en el destino; si ya está abierta allí, sus ventanas ya están aquí. " +
                "Es la misma instancia: lo que hagas en un sitio se ve en el otro.",
        )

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

/** Whether a window of [windowAppId] belongs to app [id], as the agent matches them (by id or WM class). */
internal fun matches(id: String, catalog: List<RemoteCatalogApp>?, windowAppId: String): Boolean {
    if (windowAppId.equals(id, ignoreCase = true)) return true
    val wmClass = catalog?.firstOrNull { it.id == id }?.wmClass ?: return false
    return windowAppId.equals(wmClass, ignoreCase = true)
}
