---
Nombre: 'AppsView'
Tipo: 'Componente UI'
Área: 'Terminal'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Feature'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/AppsView.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.ui'
Resumen: 'Pestaña de una sesión de aplicaciones remotas (ADR-0034): estado de la conexión con reconectar, avisos del agente, la lista de apps publicadas con cuántas ventanas tiene abiertas cada una y un botón para abrirla en el destino (APPS_LAUNCH), y el catálogo de apps del destino con búsqueda para elegir cuáles se publican. Al cambiar la selección guarda Session.apps (onPublish) y la manda al agente con SessionTab.publishApps, que reenvía APPS_HELLO sin reconectar. SessionsArea la elige en lugar de TerminalView cuando SessionTab.isApps; en escritorio las ventanas las abre solas RemoteAppWindows, y cada app publicada tiene un selector para ocultarla o no en el monitor del destino (SessionTab.hideOnHost, ADR-0037; con un agente anterior a la versión 5 no sale). En Android (remoteAppOpener distinto de null) lista además las ventanas de cada app, para abrirlas en su actividad o cerrarlas en el destino, y ofrece el acceso directo en el inicio. Enseña también la confirmación de la clave del servidor, nueva o cambiada.'
Última modificación: 2026-12-16T18:24:13+01:00
---

# AppsView

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[AppsView.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/AppsView.kt).

Es la pestaña de [[ADR-0034 Aplicaciones remotas en modo espejo]]; los datos
los da [[AppsTransport]] y las ventanas las pinta [[RemoteAppWindows]] en
escritorio y [[RemoteAppScreen]] en Android.
