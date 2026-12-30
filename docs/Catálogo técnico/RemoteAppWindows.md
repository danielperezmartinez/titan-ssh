---
Nombre: 'RemoteAppWindows'
Tipo: 'Componente UI'
Área: 'UI compartida'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Aplicación'
Fuente: 'shared/src/desktopMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppWindows.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.ui'
Resumen: 'Ventanas nativas de las aplicaciones remotas (ADR-0034), solo en escritorio: main() la llama dentro de application y abre una Window de Compose por cada ventana remota de cada sesión de RemoteAppsHub, con el título y el icono de la app del destino. Pinta solo la zona de contenido de la ventana remota, a un píxel por píxel, sin sus decoraciones; la atenúa y añade (reconectando) al título mientras no hay conexión. Lleva al destino el ratón, la rueda, el teclado físico (HardwareTyping), el foco (también a RemoteClipboard) y el cierre, y pone sobre las ventanas el cursor que tiene el destino (RemoteApps.cursor, un cursor propio de AWT del tamaño que pide el sistema, puesto directamente en el componente de AWT). Si la app dibuja su propia barra (RemoteAppWindow.bare), la ventana va sin marco y esa barra la mueve, minimiza, maximiza y restaura (WindowMover, con los avisos de RemoteApps.actions). El tamaño va en los dos sentidos: si la remota cambia, esta la sigue; si el usuario la redimensiona, manda APPS_RESIZE cuando el arrastre se detiene (RESIZE_SETTLE_MILLIS). Si la misma ventana está abierta en varios equipos, el tamaño es del que se está usando (SizeClaim), y ninguna se abre mayor que el área libre de su pantalla. Los menús que se salen de la ventana remota (APPS_SHAPE) se abren como ventanas sin marco ni foco junto a ella. Pide al agente que tenga fuera de los monitores del destino las ventanas de las apps ocultas (APPS_HIDE, ADR-0037), y Ctrl+Alt+Mayús+H en una ventana lo cambia para su app (HideKey). La sobrecarga RemoteAppWindows(apps, live, send) sirve para conducirla sin SSH.'
Última modificación: 2026-12-30T22:20:21+01:00
---

# RemoteAppWindows

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[RemoteAppWindows.kt](../../shared/src/desktopMain/kotlin/io/github/danielperezmartinez/titanssh/ui/RemoteAppWindows.kt).

Pinta lo que mantiene [[AppsTransport]] (a través de `RemoteApps`) para
[[ADR-0034 Aplicaciones remotas en modo espejo]]. Las ventanas emergentes son
opacas a propósito: KWin no pinta las ventanas transparentes de AWT.

El cursor no usa `pointerHoverIcon`: Compose da por iguales dos cursores
propios cualesquiera (`AwtCursor.equals` solo compara el tipo) y se quedaría
con el primero.

[WindowMover.kt](../../shared/src/desktopMain/kotlin/io/github/danielperezmartinez/titanssh/ui/WindowMover.kt)
hace sobre la ventana del cliente lo que pide la barra de la app. Sin marco,
«maximizada» son los límites del área libre de la pantalla, no el estado del
sistema: AWT taparía la barra de tareas. El borde que la redimensiona mide 5 dp.

Limitación conocida: con el cliente y el destino en el mismo escritorio, cada
clic hace que el agente active la ventana real y la copia pierde el foco, así
que el teclado no se puede probar así; con dos equipos no pasa.
