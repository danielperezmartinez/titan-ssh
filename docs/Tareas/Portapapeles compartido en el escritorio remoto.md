---
Nombre: 'Portapapeles compartido en el escritorio remoto'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Llevar el portapapeles de texto e imágenes, con su panel, al escritorio remoto, en manual de serie.'
Decisiones: '[[ADR-0038 Portapapeles con imágenes y modo por sesión]]'
Bloqueada: []
Prueba: 'Copiar y pegar texto e imágenes en los dos sentidos en el escritorio remoto (KDE, GNOME, X11, Windows) desde escritorio y Android'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-21T16:00:00+01:00
---

# Portapapeles compartido en el escritorio remoto

## Objetivo

Que el escritorio remoto comparta texto e imágenes con el mismo panel y los
mismos modos. Hoy «Pegar» teclea el texto y no se puede copiar del destino.


## Criterios de finalización

- KDE y wlroots (`data-control`), X11 (selección `CLIPBOARD`) y Windows (API nativa en el ayudante de escritorio).
- GNOME, por el portal de portapapeles si la versión lo ofrece.
- Donde no se pueda, «Pegar» sigue tecleando el texto.

## Decisiones

- El escritorio remoto usa el mismo protocolo que las apps remotas: el
  `SCREEN_HELLO` versión 2 lleva un byte de flags (portapapeles, manual) y el
  agente contesta con `APPS_READY`. Después van por el mismo canal las tramas
  `APPS_CLIP_*`. La lógica común (ofertas, trozos según la red, límites) está
  en `agent/internal/clip`, que comparten apps y escritorio.
- En manual, lo copiado en el destino (también el texto) llega como oferta;
  el agente lo guarda hasta la siguiente copia y se puede traer varias veces.
- KDE va por `data-control` de Wayland (la conexión propia del agente), no por
  el portal: el portal de KDE no tiene portapapeles. wlroots, igual.
- GNOME va por el portapapeles de la sesión de Mutter (`EnableClipboard`) en
  la sesión desatendida, y por el del portal en la de siempre. Mutter manda
  los tipos MIME como `(as)`; al ofrecer hay que mandar `as`.
- En GNOME, gnome-shell se queda con la selección después de una copia que
  ofrece el agente; el agente ve una segunda copia y la vuelve a ofrecer. Es
  el mismo contenido y no molesta.
- X11 va por la selección `CLIPBOARD` (ICCCM, con INCR para lo grande) en una
  conexión X propia del agente.
- Windows va en el ayudante de escritorio, que corre en la sesión del
  usuario: ventana solo de mensajes, `AddClipboardFormatListener`,
  renderizado diferido. Texto en `CF_UNICODETEXT`; imágenes en el formato
  `PNG` y en `CF_DIB`. No se toma lo que lleva la marca de los gestores de
  contraseñas, y lo ofrecido no entra en el historial del portapapeles.
- En el visor: el panel se abre con Ctrl+Alt+Mayús+C o con el botón del
  portapapeles de la barra de teclas; Ctrl+Alt+Mayús+V envía y pega. «Pegar»
  sigue tecleando el texto; si en el portapapeles solo hay una imagen, la
  envía y pulsa Ctrl+V en el destino.

## Verificación

- Pruebas: `go test -race` de `internal/clip`, `apps`, `screen`, `protocol`
  y `winclip` (conversión DIB↔PNG); `go vet` también con `GOOS=windows`.
  Kotlin: `ScreenFramesTest` (hello v2), `RemoteClipboard*`, `ScreenTransport*`
  y `AppsTransport*` en `desktopTest`.
- X11 (contenedor `titan-test-x11`): `TestLiveClipboard` con xclip (texto, 1 MB
  por INCR, imagen, los dos sentidos) y de punta a punta con `titan-screenprobe`
  en manual y automático, con texto e imagen.
- wlroots (`titan-test-wlroots`): de punta a punta con texto e imagen, manual
  y automático.
- GNOME (`titan-test-gnome`, Mutter 48, sesión desatendida): dos agentes a la
  vez, uno ofrece y el otro trae; texto e imagen PNG llegan idénticos.
- Windows 11 (VM de pruebas): `TestLiveClipboard` de `winclip` en el
  escritorio del usuario (3 de 3), con PowerShell y Windows Forms: texto con
  acentos e imagen ofrecidos y pegados, y copiados de vuelta. De punta a punta
  con `titan-screenprobe` por SSH → `--screen` → ayudante: texto en manual y en
  automático, e imagen 300×200 en manual, en los dos sentidos. Salieron y se
  arreglaron tres fallos: un bloqueo al crear la ventana, la app que copia sin
  poder abrir el portapapeles mientras el agente lo leía, y copias anunciadas
  dos veces.
- KDE (`titan-test-kde`, KWin 6.3): `TestLiveWaylandClipboard` contra el
  compositor. El escritorio remoto completo de KDE no arranca en el
  contenedor (sin GPU), así que no se ha probado de punta a punta.
- Sin probar: la ruta del portal de GNOME (la que pide permiso con un
  diálogo), KDE real de punta a punta y el visor con el panel en las apps de
  escritorio y Android (compila y pasan sus pruebas, pero no lo he manejado en
  una pantalla). Tampoco el historial del portapapeles de Windows (Win+V) con
  lo pegado desde el cliente.

## Cómo probarlo

**Dónde:** la canary desde el commit `6794f6b` de `main` (o posterior), en el cliente
de escritorio y en Android. Destinos: un KDE Plasma (Wayland), un GNOME, un
X11 y `<destino-windows>`, con el agente de esa canary.

**Preparación:** una sesión de tipo escritorio remoto contra cada destino. El
modo de portapapeles de la sesión (editor de la sesión) viene en manual; para
probar el automático, cámbialo.

**Pasos (en cada destino):**

1. Abre el escritorio remoto. En el cliente copia un texto, abre el panel del
   portapapeles (botón de la barra de teclas o Ctrl+Alt+Mayús+C) y pulsa
   «Pegar en el host»; en el destino pega con Ctrl+V en un editor.
2. En el destino copia otro texto. En el panel aparece; pulsa «Traer a este
   PC» y pégalo en una app del cliente.
3. Repite 1 y 2 con una imagen (una captura de pantalla). Con solo una imagen
   en el portapapeles, la tecla «Pegar» de la barra la envía y pega.
4. En automático: lo copiado en el destino llega solo al portapapeles del
   cliente, y lo copiado en el cliente se pega en el destino al volver a la
   ventana del escritorio remoto.
5. En GNOME sin el modo desatendido, la primera vez sale el diálogo del
   portal: el permiso de portapapeles debe aparecer y, aceptado, funcionar.
6. En Windows, copia una contraseña desde un gestor de contraseñas: no debe
   llegar al cliente. Lo pegado desde el cliente no debe salir en Win+V.

**Qué debe pasar:** el contenido llega idéntico en los dos sentidos; un
texto de más de 1 MB o una imagen de más de 32 MB da un aviso en el visor y
no se trae.

**Si falla:** el destino y su versión, el modo, el paso, y el registro del
agente con `TITAN_AGENT_DEBUG=1` (solo lleva pasos, tipos y tamaños, nunca el
contenido).

## Resultado

<Se rellena al completar.>
