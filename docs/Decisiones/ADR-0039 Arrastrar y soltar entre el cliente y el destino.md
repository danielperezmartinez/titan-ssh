---
Nombre: 'Arrastrar y soltar entre el cliente y el destino'
Número: 39
Estado: 'Propuesta'
Resumen: 'Soltar texto, imágenes y archivos del cliente sobre una aplicación remota o el escritorio remoto hace que la app del destino lo reciba como un arrastre de verdad: el agente sube primero el contenido por trozos (como ADR-0038) a una carpeta privada del destino y después inyecta allí un arrastre real que suelta en el mismo punto (superficie propia invisible en Wayland, XDND en X11, OLE en Windows). Donde no se puede inyectar (GNOME en Wayland) se guarda en Descargas y se avisa. Sobre una terminal SSH se sube y se escribe la ruta; sobre el explorador SFTP se sube a esa carpeta. Sacar arrastrando de una ventana remota al cliente también es viable: el agente captura el arrastre del destino bajo el puntero y el cliente empieza uno local. Comprobado en KWin 6 los dos sentidos.'
Decisión: 'Arrastre real inyectado en el destino tras subir el contenido por el canal del agente con tramas APPS_DROP propias (protocolo de apps 7 y bit de SCREEN_HELLO), con guardado en Descargas como respaldo; subida y ruta en la terminal; subida directa en SFTP; y arrastre de salida capturando el del destino.'
Consecuencias: 'Soltar funciona en KDE, wlroots, X11 y Windows como en local, y sacar archivos de las ventanas remotas en KDE. Se añaden tramas y una carpeta de soltados en el destino que se limpia sola. GNOME en Wayland se queda en el respaldo. El agente mueve el puntero real del destino y pulsa su botón durante el arrastre.'
Reemplaza: []
Reemplazada por: []
Fecha de creación: 2026-12-18T13:00:00+01:00
Última modificación: 2026-12-18T16:00:00+01:00
---

# ADR-0039 · Arrastrar y soltar entre el cliente y el destino

Tareas: [[Arrastrar y soltar entre el cliente y el destino]] (paraguas),
[[Soltar en las aplicaciones remotas y el escritorio remoto]],
[[Soltar en la terminal SSH y el explorador SFTP]] y
[[Sacar arrastrando de las ventanas remotas al cliente]]. Se apoya en
[[ADR-0038 Portapapeles con imágenes y modo por sesión]] (trozos y tamaños),
[[ADR-0034 Aplicaciones remotas en modo espejo]] y
[[ADR-0031 Escritorio remoto en Wayland, Windows y casos de borde]].

## Contexto

- El usuario quiere arrastrar como en local: un archivo del Explorador o de
  Dolphin al chat de una app remota o a una carpeta de Dolphin en el destino,
  una imagen de un navegador, un texto seleccionado; y al revés, sacar un
  archivo de una ventana remota al escritorio del cliente.
- En los tres sistemas, quien suelta entrega una lista de tipos y la app que
  recibe elige y pide los datos al soltar. Un archivo se entrega por su ruta
  (`text/uri-list` en Linux, `CF_HDROP` en Windows): tiene que existir **en el
  destino** antes de soltar.
- Ningún compositor ofrece a un programa sin ventanas una forma de «soltar
  aquí». Hay que hacerse pasar por una app que arrastra.

### Qué se puede hacer en cada destino (investigado el 2026-12-18)

| Destino | Inyectar el arrastre | Límites |
|---|---|---|
| **KDE Plasma, Wayland** (apps y escritorio remotos) | Sí. Una superficie de 8×8 transparente en la capa *overlay* de `zwlr_layer_shell_v1` bajo el punto; el puntero del agente (`org_kde_kwin_fake_input` o el portal) la pulsa; con ese serial, `wl_data_device.start_drag`; la superficie deja de recibir el puntero (región de entrada vacía), un movimiento de un píxel hace que el compositor mire debajo, y al soltar el botón la app de debajo recibe `drop`. **Comprobado** en KWin 6 anidado: una app GTK 4 recibió el archivo y el texto, y soltar sobre el escritorio vacío acaba en «rechazado». | Mueve el puntero real del destino y pulsa su botón izquierdo (como ya hace toda la entrada de ADR-0034). Las apps de Xwayland las alcanza el puente de KWin. |
| **wlroots** (Sway, Hyprland…) | Sí, igual, con el puntero virtual. | Sin probar; depende de que el compositor tenga *layer shell* (todos los wlroots lo tienen). |
| **GNOME, Wayland** | No: Mutter no tiene *layer shell* y no deja colocar una ventana propia bajo un punto. | Respaldo (ver abajo). |
| **X11** | Sí, sin pulsar: el agente es una fuente XDND. Toma `XdndSelection` con una ventana propia, busca la ventana con `XdndAware` bajo el punto y le manda `XdndEnter`/`Position`/`Drop`; contesta las peticiones de la selección con los datos. | Las apps que exigen el botón pulsado durante el arrastre son raras; si alguna falla, se pulsa con XTEST. |
| **Windows** | Sí, en el ayudante de escritorio (ADR-0016): `DoDragDrop` con un `IDataObject` del propio shell para los archivos (`SHCreateDataObject` sobre sus PIDL, que ya trae `CF_HDROP` y los formatos del Explorador) y un `IDropSource` propio en Go (dos métodos, con `syscall.NewCallback`) que decide cuándo soltar sin depender del botón real. El cursor se mueve con `SendInput`. | Sin cgo, pero es COM a mano: se aísla en un fichero con sus tests. Las apps con más privilegios (UIPI) no aceptan lo que suelta un proceso normal, como pasa en local. |

**Respaldo**, donde no se puede inyectar o la inyección falla: los archivos
se guardan en la carpeta de descargas del destino (`xdg-user-dir DOWNLOAD`,
`%USERPROFILE%\Downloads`) y el cliente avisa de dónde están. Un texto
soltado solo, sin archivos, no tiene respaldo: el cliente avisa de que ese
destino no admite soltar texto (pegarlo con el portapapeles sí funciona).

**Alternativas descartadas para inyectar:**

- **Subir y pegar en la posición** (clic en el punto y Ctrl+V con la lista de
  archivos en el portapapeles): el clic tiene efectos (selecciona, abre,
  activa botones) y muchas apps pegan un archivo distinto de como lo reciben
  arrastrado (Dolphin pega en la carpeta abierta, no en la que está bajo el
  punto). Queda solo para el texto en el respaldo.
- **Portales de Wayland**: el portal `RemoteDesktop` no tiene arrastre, solo
  portapapeles.
- **Un ayudante en PowerShell/.NET** en Windows: tarda un segundo en arrancar
  y depende de la política de ejecución de scripts.

## Decisión

### Soltar del cliente en el destino

1. El cliente acepta lo que se suelta sobre una ventana de app remota y sobre
   la vista del escritorio remoto: **texto**, **archivos** (y carpetas, con
   todo su contenido) e **imágenes** sin archivo (la de un navegador), que
   viajan como un PNG con nombre propio.
2. El cliente manda `APPS_DROP` con el punto (ventana y píxel, o píxel del
   escritorio) y la lista de piezas (tipo, tamaño y nombre, nunca el
   contenido). El texto va dentro, hasta `MaxClipText`.
3. El agente pide cada archivo **por trozos, uno cada vez** (`APPS_DROP_GET` /
   `APPS_DROP_DATA`), con el mismo ajuste de tamaño de trozo de ADR-0038: el
   ratón y las ventanas siguen fluidos mientras sube. Los escribe en una
   carpeta privada del destino (Linux `~/.cache/titan-ssh[-canary]/drops/<id>/`,
   0700; Windows `%LOCALAPPDATA%\titan-ssh[-canary]\drops\<id>\`) y borra al
   arrancar las de más de 24 horas.
4. Con todo en disco, el agente inyecta el arrastre en el **mismo punto**, con
   los tipos que correspondan: `text/uri-list` (y `CF_HDROP`) para archivos,
   también `image/png` si es una sola imagen, y el texto en sus tipos de
   texto. Ofrece copiar y mover: si la app mueve (Dolphin), el archivo sale de
   la carpeta de soltados.
5. El agente contesta `APPS_DROP_DONE` con el resultado (hecho, rechazado por
   la app de debajo, guardado en Descargas, error), y el cliente lo enseña
   como aviso cuando no es «hecho». Mientras sube, el cliente enseña el
   progreso y deja cancelar.
6. Límite: **1 GiB por soltado**, sumando todas las piezas (elegido por el
   usuario el 2026-12-18). El respaldo en Descargas también lo eligió él.
7. Solo en sesiones con el portapapeles en automático o manual, no en
   desactivado: soltar es un gesto explícito, como elegir en el panel.

### Terminal SSH y explorador SFTP

8. Sobre una terminal SSH: los archivos e imágenes se suben por SFTP a la
   carpeta privada de pegados de la tarea
   [[Pegar imágenes en la terminal y en el explorador SFTP]] y se escriben sus
   rutas como un pegado, sin Intro (la misma función, `pasteFiles`). El texto
   se pega tal cual.
   Si lo soltado trae archivos, se usan los archivos y no el texto que los
   acompaña. Las carpetas no se suben a la terminal.
9. Sobre el explorador SFTP: se suben a la carpeta abierta, con la bandeja de
   transferencias y los conflictos que ya tiene. Las carpetas soltadas se
   quedan fuera por ahora (el botón de subir tampoco sube carpetas).

### Sacar arrastrando del destino al cliente

10. Cuando el usuario arrastra dentro de una ventana remota y el puntero sale
    de ella con el botón pulsado, el cliente pide al agente que capture el
    arrastre del destino: el agente pone su superficie bajo el puntero del
    destino, recibe la oferta (tipos, y con `text/uri-list` las rutas, que
    lee sin soltar), contesta con la lista de piezas y cancela el arrastre en
    el destino. **Comprobado** en KWin 6: se leyeron la ruta y el texto
    durante el arrastre y la app de origen lo vio cancelado.
11. El cliente empieza un arrastre local con esas piezas (AWT en escritorio,
    `startDragAndDrop` global en Android) y trae su contenido por trozos
    nada más recibir la oferta, a una carpeta propia dentro de la temporal
    del cliente que se borra al día; la app que lo recibe antes de que esté
    todo espera. El agente acota el punto a la ventana: el puntero del
    destino se quedó en su borde.
12. Primero KDE; X11 (ventana XDND propia bajo el puntero) y Windows
    (`IDropTarget` en una ventana del ayudante) después, en la misma tarea si
    da tiempo.

### Android

13. Las vistas de app remota, escritorio remoto, terminal y SFTP aceptan lo
    que se suelta desde otra app en pantalla partida o en ventana flotante
    (`ClipData` con URI de contenido, con `requestDragAndDropPermissions`).
    Sacar del destino a otra app usa un URI de contenido del proveedor propio.

### Protocolo

14. Protocolo de apps versión 7: bit 3 `AppsDrop` en `APPS_HELLO` (el 2 es
    el modo manual del portapapeles), bit 2 `AppsReadyDrop` en `APPS_READY`
    (el agente toma soltados en este destino, aunque sea con el respaldo). En
    el escritorio remoto, el bit 2 `ScreenDrop` en los *flags* de
    `SCREEN_HELLO` versión 2 y la misma respuesta `APPS_READY`, como el
    portapapeles de la tarea [[Portapapeles compartido en el escritorio
    remoto]], con la ventana 0. Tramas nuevas con los tipos 60 a 66:
    `APPS_DROP`, `APPS_DROP_GET`, `APPS_DROP_DATA`, `APPS_DROP_DONE`,
    `APPS_DROP_CANCEL`, y para sacar arrastrando `APPS_DRAG_OUT` (cliente →
    agente) y `APPS_DRAG_OFFER` (la lista de piezas, que el cliente pide con
    `APPS_DROP_GET`; sus ids llevan el bit 31). Con un extremo anterior no se
    ofrece soltar.
15. Nada del contenido ni de los nombres de archivo va a los registros.

## Alternativas consideradas

- **Subir por SFTP en vez de por el canal del agente**: más rápido con mucha
  latencia, pero el agente tendría que esperar a un fichero que escribe otro
  canal y la sesión de apps no tiene SFTP propio. Se usa solo en la terminal y
  en el explorador SFTP, que ya lo tienen.
- **Soltar enseguida y subir mientras la app lee**: más rápido a la vista,
  pero las apps esperan los datos unos segundos como mucho al soltar (Qt y GTK
  cortan) y un archivo grande no llega a tiempo.
- **Pegar en la posición**: ver Contexto.

## Consecuencias

- Positivas: soltar funciona como en local en KDE, wlroots, X11 y Windows, con
  la entrada fluida mientras sube; la terminal y SFTP reutilizan lo de la fase
  4 de ADR-0038.
- Negativas / compromisos: el agente mueve el puntero real del destino y pulsa
  su botón durante unas décimas de segundo; el contenido soltado queda hasta
  24 horas en una carpeta privada del destino; en GNOME Wayland solo hay el
  respaldo; en Windows hay COM escrito a mano en el ayudante.
