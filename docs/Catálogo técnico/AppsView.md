---
Nombre: 'AppsView'
Tipo: 'Componente UI'
Área: 'Terminal'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Feature'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/AppsView.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.ui'
Resumen: 'Pestaña de una sesión de aplicaciones remotas (ADR-0034): estado de la conexión con reconectar, avisos del agente, la lista de apps publicadas con cuántas ventanas tiene abiertas cada una y un botón para abrirla en el destino (APPS_LAUNCH), y el catálogo de apps del destino con búsqueda para elegir cuáles se publican. Al cambiar la selección guarda Session.apps (onPublish) y la manda al agente con SessionTab.publishApps, que reenvía APPS_HELLO sin reconectar. SessionsArea la elige en lugar de TerminalView cuando SessionTab.isApps; las ventanas en sí las abre RemoteAppWindows.'
Última modificación: 2026-12-15T18:45:00+01:00
---

# AppsView

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[AppsView.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/AppsView.kt).

Es la pestaña de [[ADR-0034 Aplicaciones remotas en modo espejo]]; los datos
los da [[AppsTransport]] y las ventanas las pinta [[RemoteAppWindows]].
