---
Nombre: 'AppsTransport'
Tipo: 'Servicio'
Área: 'Terminal'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Feature'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/AppsTransport.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.terminal'
Resumen: 'Extremo cliente de una sesión de aplicaciones remotas (ADR-0034, canary): ejecuta titan-agent --apps por un SshExecChannel, manda APPS_HELLO (versión 4) con la calidad, si se comparte el portapapeles, si el ratón del destino sigue al pasar por encima (AppsSettings.hover) y los ids de las apps publicadas, pide el catálogo y aplica cada AppsFrame a un RemoteApps, contestando APPS_ACK a cada APPS_FRAME_END. RemoteApps guarda las ventanas (número, app, título, padre, si va sin marco, tamaño, zona de contenido, forma de los menús que sobresalen) con un búfer de píxeles por ventana y la imagen del cursor del destino (CURSOR_SHAPE), publica en actions lo que el uso de la app hizo a su ventana (APPS_ACTION), y al reconectar empareja las ventanas viejas por app y título para que conserven su clave; las que no vuelven en STALE_GRACE_MILLIS se descartan. RemoteApps.ready es la respuesta del agente (APPS_READY): sin ella no se mandan las tramas de ADR-0036. send() manda entrada, foco, cierre, cambio de tamaño y lanzamientos; close() es seguro antes de que run() abra el canal. Si run() termina sin conectar, deja el motivo (BYE, TITAN_AGENT_ERROR o código de salida) como AgentTransport. Lo conduce SessionTab cuando la sesión es SessionType.APPS y lo registra en RemoteAppsHub; RemoteAppWindows (escritorio) y RemoteAppScreen (Android) pintan las ventanas y AppsView la pestaña. RemoteAppsHub lleva también el ConfigController y las peticiones de los accesos directos de Android (requests), y openAppWindow abre o reutiliza la ventana de una app.'
Última modificación: 2026-12-16T11:00:00+01:00
---

# AppsTransport

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[AppsTransport.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/AppsTransport.kt)
y el modelo de ventanas en
[RemoteApps.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/RemoteApps.kt).
La cobertura headless está en `RemoteAppsTest` y `AppsFramesTest`; la prueba
contra el agente real es `AppsTransportLocalTest` (opt-in con
`TITAN_APPS_TEST=1` y `TITAN_APPS_AGENT_BIN`, solo en un escritorio KDE Plasma
Wayland).

Es el extremo **cliente** de
[[ADR-0034 Aplicaciones remotas en modo espejo]]. Comparte el encuadre de
[[AgentProtocol]] (las tramas `APPS_*` las codifica `AppsCodec`) y los
mosaicos del escritorio remoto (`drawTile` de `RemoteScreen`).

Piezas relacionadas:

- [[AgentTransport]] — el transporte del nivel 3, del que copia la forma de
  leer los rechazos del agente.
- [[AgentDiagnostics]] — el motivo `E_APPS_UNSUPPORTED` y `describeApps`.
- [[RemoteAppWindows]] — una ventana nativa del cliente por ventana remota.
- [[RemoteAppScreen]] — en Android, una pantalla por ventana remota.
- [[RemoteClipboard]] — el portapapeles compartido de la sesión.
- [[AppsView]] — la pestaña de la sesión: apps publicadas y catálogo.
