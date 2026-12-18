---
Nombre: 'ClipboardPanel'
Tipo: 'Componente UI'
Área: 'Terminal'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Feature'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/ClipboardPanel.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.ui'
Resumen: 'Panel del portapapeles compartido de una sesión remota (ADR-0038), común a escritorio y Android y a aplicaciones y escritorio remotos: enseña lo copiado en este dispositivo (principio del texto o miniatura, con decodeThumbnail por plataforma) y lo del destino solo como tipo y tamaño, con «Pegar en el host», «Enviar y pegar» y «Traer a este PC/móvil» sobre un RemoteClipboard. ClipboardKeys reconoce sus atajos en una ventana remota (Ctrl+Alt+Mayús+C abre y cierra el panel, Ctrl+Alt+Mayús+V envía y pega) y sendAndPaste() envía y pulsa Ctrl+V en el destino.'
Última modificación: 2026-12-18T16:00:00+01:00
---

# ClipboardPanel

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[ClipboardPanel.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/ui/ClipboardPanel.kt).

- Maneja un [[RemoteClipboard]]; si está abierto lo dice `RemoteClipboard.panelOpen`.
- En escritorio, [[RemoteAppWindows]] lo abre en una ventana pequeña siempre
  encima; en Android, [[RemoteAppScreen]] lo pinta sobre la ventana remota y lo
  abre el botón `[clip]` de [[KeyBarView]].
- Decisión: [[ADR-0038 Portapapeles con imágenes y modo por sesión]]. Tarea:
  [[Panel y modo manual del portapapeles compartido]].
