---
Nombre: 'Portapapeles de texto en las aplicaciones remotas'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Copiar texto en una app remota y pegarlo en el cliente, y al revés. Hecho y probado en Android y en la app de escritorio de Linux contra KDE Wayland; falta la prueba del usuario, también desde Windows.'
Decisiones: '[[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]'
Bloqueada: []
Prueba: 'Copiar y pegar texto con acentos y varias líneas entre Windows (o Android) y una app remota, en los dos sentidos'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T08:22:13+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# Portapapeles de texto en las aplicaciones remotas

Parte de [[Aplicaciones remotas del host como apps del cliente]].

## Objetivo

Que Ctrl+C en una ventana remota deje el texto en el portapapeles del cliente,
y que Ctrl+V pegue en ella lo copiado en el cliente, en escritorio y en Android.

## Punto de partida

- El agente y las tramas `APPS_*` no tienen nada de portapapeles: hará falta
  ampliar el protocolo y decidir cómo conviven versiones distintas de app y
  agente.
- En KWin, los candidatos son `ext-data-control-v1` y
  `wlr-data-control-unstable-v1`. Sin comprobar todavía en Plasma 6.8.
- En Android, `KeyBarAction.Paste` teclea el texto (`MousepadTyping.pasted`);
  sirve de alternativa si el host no deja escribir en su portapapeles.
- [[ADR-0034 Aplicaciones remotas en modo espejo]] deja fuera lo que no sea
  texto.

## Decidido

En [[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]]: el
texto del cliente solo viaja al pegar, las marcas de los gestores de contraseñas
se respetan y el límite es 1 MiB. Compartirlo con el escritorio remoto queda
fuera de esta tarea.

## Uso con titan-agent desde el móvil

Añadido el 2026-12-21. titan-agent da por hecho (supuesto F9 de «titan-agent:
ADR-0026 Frontera con titan-ssh en el uso desde el móvil») que Ctrl+V en su
ventana lee el portapapeles del equipo, que titan-ssh pone allí lo copiado en el
móvil, y que lo copiado en su ventana llega al móvil. Es justo lo que hace esta
tarea, sin nada propio de titan-agent. En la prueba del usuario conviene incluir
titan-agent abierto como app remota en el móvil: pegar en su campo un texto con
acentos copiado en el móvil (Ctrl de la barra + V, o «Pegar») y copiar un trozo
de una conversación para pegarlo en otra app del móvil. Paraguas:
[[titan-agent desde el móvil con las aplicaciones remotas]].


- Copiar y pegar texto con acentos y varias líneas en los dos sentidos, desde
  Windows y desde Android, contra KDE Wayland.
- Sin bucles entre los dos portapapeles, y nada de su contenido en los logs.

## Cómo probarlo

- **Dónde:** app y agente de la canary con este cambio, contra un destino con
  KDE Plasma en Wayland. En Android y en Windows.
- **Preparación:** una sesión de aplicaciones remotas con un editor de texto
  publicado.

1. Copiar un texto con acentos y varias líneas en otra app del cliente, entrar
   en la ventana remota y pegar (Ctrl+V).
2. Copiar en la ventana remota (Ctrl+C) y pegar en otra app del cliente.
3. En el destino, copiar una contraseña desde un gestor de contraseñas
   publicado e intentar pegarla en el cliente.

**Qué debe pasar:** en 1 y 2 llega el mismo texto. En 3 no llega nada.
**Si falla:** versión de la app, sentido en que falla y app del destino.

## Verificación

2026-12-16, contra KWin 6.8 anidado:

- Android (emulador, Android 17): de otra app a KWrite y de KWrite a otra app,
  con Ctrl+C, X y V en un teclado físico y en la barra de teclas con el teclado
  en pantalla.
- Escritorio en Linux: de KWrite local al remoto y al revés, con `ñ`, `€` y dos
  líneas.
- Tests: `RemoteClipboardTest`, `AppsFramesTest` y los de `internal/apps` en el
  agente (sin bucles, textos largos, reconexión, nada en los registros).
- 2026-12-17: el portapapeles de Windows, en los dos sentidos y con acentos
  (máquina virtual, arnés sin las ventanas de la app). Detalle en
  [[Imágenes en el portapapeles de las aplicaciones remotas]].
- Sin probar: la app completa en Windows, Klipper en marcha y un gestor de contraseñas
  real en el destino.

Al probar salió un fallo anterior: en Android, Ctrl+letra de un teclado físico
no llegaba al destino, porque Android no da carácter a esa pulsación. Corregido
en `HardwareTyping`, que también usa el escritorio remoto.

## Resultado

<Se rellena al completar.>
