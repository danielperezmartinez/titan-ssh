---
Nombre: 'Imágenes en el portapapeles de las aplicaciones remotas'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Copiar una imagen en el cliente (una captura en Windows, por ejemplo) y pegarla en una app remota, y al revés. Hecho y probado con el portapapeles real de Windows, Linux y Android contra KDE Wayland; falta la prueba del usuario.'
Decisiones: '[[ADR-0038 Portapapeles con imágenes y modo por sesión]]'
Bloqueada: []
Prueba: 'Copiar una captura, y un fichero de imagen en el Explorador, en Windows y pegarlos con Ctrl+V en una app remota, y al revés'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# Imágenes en el portapapeles de las aplicaciones remotas

## Objetivo

Que Ctrl+V en una ventana remota pegue una imagen copiada en el cliente, y que
una imagen copiada en la app remota quede en el portapapeles del cliente, en
Windows, Linux y Android. Amplía
[[Portapapeles de texto en las aplicaciones remotas]].


## Uso con titan-agent desde el móvil

Añadido el 2026-12-21. Responde, con el texto de
[[Portapapeles de texto en las aplicaciones remotas]], al supuesto F9 de
«titan-agent: ADR-0026 Frontera con titan-ssh en el uso desde el móvil»: pegar en
titan-agent una imagen copiada en el móvil. En la prueba conviene incluir copiar
una foto en el móvil (desde la galería o Chrome) y pegarla con Ctrl+V en el campo
de titan-agent abierto como app remota. Para elegir una foto sin copiarla antes,
ver [[Diálogos, carpetas y enlaces que abre una aplicación remota]]. Paraguas:
[[titan-agent desde el móvil con las aplicaciones remotas]].


- Una captura copiada en Windows se pega en una app del destino (KDE Wayland), y al revés.
- Lo mismo en la app de escritorio de Linux y en Android.
- Mover el ratón y escribir sigue fluido mientras viaja una imagen grande.
- Con una app o un agente anteriores, el texto sigue funcionando como antes.
- Comprobado si Claude Code, en una terminal publicada, pega la imagen con Ctrl+V.

## Cómo probarlo

- **Dónde:** canary de Windows posterior a la entrada de esta rama en `main`,
  contra un destino con KDE Plasma en Wayland. La app actualiza el agente sola.
- **Preparación:** una sesión de aplicaciones remotas con «Compartir el
  portapapeles» activado y una app que admita imágenes. Para pegar en Claude
  Code, el destino necesita el paquete `wl-clipboard`: sin él, Claude Code
  dice que no puede leer la imagen aunque esta ya esté en el portapapeles.

1. En Windows, hacer una captura (Win+Mayús+S), entrar en la ventana remota y
   pegar con Ctrl+V.
2. En el Explorador, copiar un fichero de imagen (PNG, JPEG, GIF o BMP) y
   pegarlo con Ctrl+V en la ventana remota.
3. Copiar una imagen en la app remota y pegarla en una app de Windows.
4. Con una captura grande, mover el ratón y escribir mientras llega.

**Qué debe pasar:** llega la misma imagen y la ventana no se para.
**Si falla:** versión de la app, sentido, app del destino y tamaño de la imagen.

## Verificación

2026-12-17, contra KWin 6.8 anidado con una app de prueba que guarda lo pegado:

- **Windows 11** (máquina virtual, runtime de la canary y el código del
  portapapeles en un arnés temporal, sin las ventanas de la app): una captura
  real de 2048×768 hacia el destino en 0,5 s y una de 2560×1440 (11 MB) hacia
  Windows, sin un píxel distinto. También texto con `ñ`, `€` y dos líneas, en
  los dos sentidos.
- **Linux** (mismo arnés, por Xwayland): los dos sentidos, sin un píxel
  distinto.
- **Android** (emulador, la app completa): imagen copiada en Chrome y pegada en
  la app remota con Ctrl+V y con la tecla «Pegar» de la barra, sin un píxel
  distinto, e imagen del destino pegada en una página de Chrome.
- **Claude Code** en un Konsole publicado: Ctrl+V da `[Image #1]`. Sin
  `wl-clipboard` en el destino avisa de que hay que instalarlo.
- **Red lenta** (subida limitada a 2 Mbit/s): los trozos tardan unos 0,3 s, 0,8 s
  como mucho. Es lo que puede esperar la entrada; no se ha probado a mano. Este
  ajuste es posterior a las pruebas de Windows y de Android.
- Tests del agente con `-race`, `:shared:desktopTest` y compilación de Android.
- Sin probar: la app completa en Windows, una imagen con transparencia, Klipper
  en marcha y una app o un agente anteriores reales (solo con tests).

2026-12-18, prueba del usuario con la canary en Windows y Claude Code en
Konsole:

- Recorte con Win+Mayús+S: Claude Code dijo que no podía leer la imagen. Su
  mensaje es «no image read · install wl-clipboard», y el destino no tenía
  `wl-clipboard`: no es un fallo de la app ni del agente.
- Fichero de imagen copiado en el Explorador: no pasaba nada. Windows lo copia
  como lista de ficheros, no como imagen. Corregido: un único fichero de imagen
  copiado (PNG, JPEG, GIF o BMP) va como esa imagen, un PNG tal cual y los
  demás convertidos, comprobando antes los píxeles sin descomprimirlo
  (`ClipboardImageFileTest`). Sin probar en Windows real.

## Resultado

<Se rellena al completar.>
