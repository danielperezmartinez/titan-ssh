---
Nombre: 'RemoteClipboard'
Tipo: 'Servicio'
Área: 'Terminal'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Feature'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/RemoteClipboard.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.terminal'
Resumen: 'Portapapeles de texto compartido entre el cliente y el destino de una sesión de aplicaciones remotas (ADR-0036). focus() le dice qué ventana remota tiene el foco y run() atiende los avisos de uno en uno. Anuncia lo copiado aquí sin enviarlo, contesta con el texto cuando una app del destino lo pega y guarda aquí lo copiado allí. LocalClipboard (expect createLocalClipboard) es el portapapeles del dispositivo: state() da una marca de la copia y la sesión de la que vino, sin leer el texto en Android, para no hacer saltar su aviso.'
Última modificación: 2026-12-16T11:00:00+01:00
---

# RemoteClipboard

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[RemoteClipboard.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/RemoteClipboard.kt)
(test `RemoteClipboardTest`).

Decisión: [[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]].
Lo crea `SessionTab` si la sesión comparte el portapapeles, y recibe las tramas
de [[AppsTransport]]. Su contenido no se escribe nunca en los registros.
