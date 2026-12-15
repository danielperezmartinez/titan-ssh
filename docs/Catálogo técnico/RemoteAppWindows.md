---
Nombre: 'RemoteAppWindows'
Tipo: 'Componente UI'
Área: 'UI compartida'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Aplicación'
Fuente: 'shared/src/desktopMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppWindows.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.ui'
Resumen: 'Ventanas nativas de las aplicaciones remotas (ADR-0034), solo en escritorio: main() la llama dentro de application y abre una Window de Compose por cada ventana remota de cada sesión de RemoteAppsHub, con el título y el icono de la app del destino. Pinta solo la zona de contenido de la ventana remota, a escala 1, sin sus decoraciones; la atenúa y añade (reconectando) al título mientras no hay conexión. Lleva al destino el ratón, la rueda, el teclado físico (HardwareTyping), el foco y el cierre, y pone sobre las ventanas el cursor que tiene el destino (RemoteApps.cursor, un cursor propio de AWT del tamaño que pide el sistema). El tamaño va en los dos sentidos: si la remota cambia, esta la sigue; si el usuario la redimensiona, manda APPS_RESIZE cuando el arrastre se detiene (RESIZE_SETTLE_MILLIS). Los menús que se salen de la ventana remota (APPS_SHAPE) se abren como ventanas sin marco ni foco junto a ella. La sobrecarga RemoteAppWindows(apps, live, send) sirve para conducirla sin SSH.'
Última modificación: 2026-12-15T22:30:00+01:00
---

# RemoteAppWindows

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[RemoteAppWindows.kt](../../shared/src/desktopMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppWindows.kt).

Pinta lo que mantiene [[AppsTransport]] (a través de `RemoteApps`) para
[[ADR-0034 Aplicaciones remotas en modo espejo]]. Las ventanas emergentes son
opacas a propósito: KWin no pinta las ventanas transparentes de AWT.

Limitación conocida: con el cliente y el destino en el mismo escritorio, cada
clic hace que el agente active la ventana real y la copia pierde el foco, así
que el teclado no se puede probar así; con dos equipos no pasa.
