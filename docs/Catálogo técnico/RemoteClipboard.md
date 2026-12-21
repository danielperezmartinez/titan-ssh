---
Nombre: 'RemoteClipboard'
Tipo: 'Servicio'
Área: 'Terminal'
Feature: 'Aplicaciones remotas'
Estado: 'En revisión'
Ámbito: 'Feature'
Fuente: 'shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/RemoteClipboard.kt'
Entrada pública: 'io.github.danielperezmartinez.titanssh.terminal'
Resumen: 'Portapapeles de texto e imágenes compartido entre el cliente y el destino de una sesión de aplicaciones remotas o de escritorio remoto (ADR-0036, ADR-0038), en el modo de la sesión (mode: ClipboardMode AUTO, MANUAL u OFF; con OFF no se crea). focus() le dice qué ventana remota tiene el foco, ready() lo que acepta el agente y run() atiende los avisos de uno en uno. En automático anuncia lo copiado aquí sin enviarlo, contesta con el texto, o con la imagen en PNG por trozos (pieceSize los ajusta a la red), cuando una app del destino lo pega y guarda aquí lo copiado allí. En manual no cruza nada solo: host da el tipo y el tamaño de lo copiado en el destino, bring() lo trae por trozos y sendToHost() hace del portapapeles del destino el de aquí; transfer da el progreso, panelOpen/showPanel el panel abierto y localPreview() lo de aquí para enseñarlo. LocalClipboard (expect createLocalClipboard) es el portapapeles del dispositivo: state() da una marca de la copia, si es texto, imagen o ambos, y la sesión de la que vino, sin leer el contenido en Android, para no hacer saltar su aviso.'
Última modificación: 2026-12-18T16:00:00+01:00
---

# RemoteClipboard

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[RemoteClipboard.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/RemoteClipboard.kt)
(test `RemoteClipboardTest`).

Decisiones: [[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]
y [[ADR-0038 Portapapeles con imágenes y modo por sesión]]. En Android,
`ClipboardImageProvider` da la imagen que vino del destino a la app que la pega.
Lo crea `SessionTab` si la sesión comparte el portapapeles, y recibe las tramas
de [[AppsTransport]]. Lo enseña y lo maneja [[ClipboardPanel]]. Su contenido no se escribe nunca en los registros.
