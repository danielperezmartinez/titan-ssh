---
Nombre: 'RemoteAppScreen'
Tipo: 'Componente UI'
Área: 'UI compartida'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Aplicación'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppScreen.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.ui'
Resumen: 'Una ventana de una aplicación remota a pantalla completa en el móvil (ADR-0035). Pide al destino que enseñe la ventana en una pantalla invisible con el tamaño en dp y la densidad del móvil (APPS_SCREEN, ADR-0036), también al girar y con el teclado abierto, y la pinta píxel a píxel con sus menús y su último diálogo encima. Toque directo: tocar es clic, deslizar es rueda, mantener es clic derecho, mantener y mover es arrastrar, dos dedos hacen zoom. Lleva la barra de teclas y el teclado del móvil, y sin conexión deja la última imagen con el aviso y reconectar. RemoteAppOpener (expect remoteAppOpener, null en escritorio) abre la actividad de una ventana y ancla accesos directos. RemoteAppPane tiene la geometría y StickyTyping los modificadores pegajosos, que comparte con MousepadView.'
Última modificación: 2026-12-16T11:00:00+01:00
---

# RemoteAppScreen

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[RemoteAppScreen.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppScreen.kt),
[RemoteAppPane.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppPane.kt)
(test `RemoteAppPaneTest`) y la parte de Android en
[RemoteAppOpener.android.kt](../../shared/src/androidMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppOpener.android.kt)
y
[RemoteAppActivity.kt](../../androidApp/src/main/kotlin/io/github/danielperezmartinez/titanssh/android/RemoteAppActivity.kt).

Decisiones: [[ADR-0035 Aplicaciones remotas en Android como actividades]] y
[[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]. Los
datos son de [[AppsTransport]]; en escritorio su equivalente es
[[RemoteAppWindows]].

- Cada ventana es una tarea de recientes, identificada por su URI
  (`titan-app://<pestaña>/<ventana>`).
- `leaveRemoteWindow` devuelve la ventana a su sitio en el destino; la actividad
  la llama 5 segundos después de dejar de verse, o al cerrarse.
- Con un agente anterior a la versión 4, solo se cambia el tamaño de la ventana.
- El acceso directo abre `OpenRemoteAppActivity`, no `MainActivity`: el launcher
  vaciaría su tarea y con ella las sesiones abiertas. Por lo mismo,
  `MainActivity` es `singleTop`.
- Los iconos del destino llegan en PNG o SVG; los SVG los dibuja AndroidSVG, sin
  entidades internas porque el fichero viene del destino.
