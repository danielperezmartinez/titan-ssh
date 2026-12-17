---
Nombre: 'RemoteClipboard'
Tipo: 'Servicio'
Área: 'Terminal'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Feature'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/RemoteClipboard.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.terminal'
Resumen: 'Portapapeles de texto e imágenes compartido entre el cliente y el destino de una sesión de aplicaciones remotas (ADR-0036, ADR-0038). focus() le dice qué ventana remota tiene el foco y run() atiende los avisos de uno en uno. Anuncia lo copiado aquí sin enviarlo, contesta con el texto, o con la imagen en PNG por trozos (pieceSize los ajusta a la red), cuando una app del destino lo pega y guarda aquí lo copiado allí. LocalClipboard (expect createLocalClipboard) es el portapapeles del dispositivo: state() da una marca de la copia, si es texto, imagen o ambos, y la sesión de la que vino, sin leer el contenido en Android, para no hacer saltar su aviso.'
Última modificación: 2026-12-17T18:30:00+01:00
---

# RemoteClipboard

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[RemoteClipboard.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/RemoteClipboard.kt)
(test `RemoteClipboardTest`).

Decisiones: [[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]
y [[ADR-0038 Portapapeles con imágenes y modo por sesión]]. En Android,
`ClipboardImageProvider` da la imagen que vino del destino a la app que la pega.
Lo crea `SessionTab` si la sesión comparte el portapapeles, y recibe las tramas
de [[AppsTransport]]. Su contenido no se escribe nunca en los registros.
