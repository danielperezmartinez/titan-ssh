---
Nombre: 'Teclado del móvil en las aplicaciones remotas'
Estado: 'Pendiente'
Estado desde: 2026-12-21
Resumen: 'Escribir en una app remota con el teclado del móvil como en una app de Android: que se abra al enfocar un campo de texto de la app y se cierre al quitarle el foco, que acentos, emojis, autocorrección y dictado lleguen como texto ya compuesto y Enter, Retroceso, flechas y Ctrl+tecla como teclas, y que con el teclado abierto el campo enfocado siga a la vista. Hoy el teclado solo se abre con [kbd]. Su primera parte es una comprobación previa de la Fase 4 de titan-agent: escribir con acentos en su campo.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-21T15:00:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# Teclado del móvil en las aplicaciones remotas

Parte de [[titan-agent desde el móvil con las aplicaciones remotas]]. Responde a
los supuestos F6, F7 y F8 de «titan-agent: ADR-0026 Frontera con titan-ssh en el
uso desde el móvil».

## Objetivo

Que escribir en una app remota desde el móvil sea como en una app de Android.
titan-agent es el caso que lo pide (su editor de mensajes), pero vale para
cualquier app: Obsidian, KWrite, un formulario.

## Punto de partida

- **Abrir y cerrar (F6).** El teclado solo se abre y se cierra con `[kbd]` de la
  barra de teclas (`RemoteAppScreen`). El cliente no sabe qué tiene el foco en el
  destino.
- **Texto (F7).** Lo escrito pasa por el campo oculto que captura el teclado
  (`SoftKeyboardCapture`, el mismo que el mouse pad) y llega como texto; las teclas
  especiales, como teclas. El agente lo teclea en KWin con
  `org_kde_kwin_fake_input` por keysyms, que en las pruebas de
  [[Aplicaciones remotas del host como apps del cliente]] dio bien acentos, ñ, €
  y AltGr. No se ha probado con autocorrección, sustitución de palabras, emojis
  ni dictado. Ctrl+tecla sale de la tecla Ctrl de la barra o de un teclado físico
  (`HardwareTyping`). Ver también [[Sugerencias del teclado del móvil y letras perdidas]].
- **Alto (F8).** Al salir o esconderse el teclado se vuelve a pedir la pantalla
  invisible con el alto que queda
  ([[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]],
  punto 8), así que la ventana ya encoge. Falta verlo con titan-agent.

## Comprobación previa de la Fase 4 de titan-agent

Antes de diseñar, titan-agent necesita saber si hoy se puede escribir en su campo
desde el móvil. Pasos, con el agente canary actualizado en el destino:

1. Abrir titan-agent como aplicación remota en el móvil, tocar el campo del chat y
   abrir el teclado con `[kbd]`.
2. Escribir `áéíóú ñ ¿? €` y un emoji; dejar que la autocorrección cambie una
   palabra y dictar una frase.
3. Enter (en el editor de titan-agent es salto de línea), Retroceso, flechas, y
   Ctrl+Enter con la Ctrl de la barra (envía).
4. Con el teclado abierto, que el campo siga a la vista.

Se apunta aquí qué llegó bien y qué no, y se avisa a titan-agent.

**Sin móvil, 2026-12-21:** con `titan-appsprobe` en un KWin anidado, el texto
`Árbol ñandú ¿qué tal? €`, Enter, Esc y Ctrl+Enter llegan bien al editor de
titan-agent (detalle en
[[titan-agent desde el móvil con las aplicaciones remotas]]). Es el mismo camino
del agente que usa el móvil, pero no pasa por el teclado de Android: faltan
emojis, autocorrección, dictado y la barra de teclas en un móvil.

## Por decidir

- **De dónde sale el foco (F6).** titan-agent avisa del foco por la vía estándar
  de Wayland (`text-input-v3`, que usa GPUI). Quien lo recibe es KWin, no el
  agente. Vías a investigar:
  - registrarse como método de entrada en KWin (`input-method`, la vía de los
    teclados virtuales como Maliit): recibe «activar» y «desactivar» al enfocar
    un campo, y además puede entregar texto compuesto (`commit_string`) en vez de
    teclearlo. Solo hay un método de entrada a la vez y se elige en los ajustes
    de Plasma; habría que ver si el agente puede serlo solo mientras hay una
    ventana en el móvil;
  - las propiedades de D-Bus del teclado virtual de KWin
    (`/VirtualKeyboard`), si dicen cuándo la app activa pide texto sin tener un
    método de entrada propio.
  Con el foco, el cliente abriría el teclado al enfocar y lo cerraría al
  desenfocar; `[kbd]` seguiría para forzarlo.
- **Texto compuesto (F7).** Si con keysyms falla algo (emojis, sustituciones de
  la autocorrección), mandarlo como texto por el método de entrada.

## Criterios de finalización

- La comprobación previa está hecha y comunicada a titan-agent.
- Tocar un campo de texto de titan-agent abre el teclado; tocar fuera, o que el
  campo pierda el foco, lo cierra. Lo mismo en KWrite u Obsidian.
- Acentos, emojis, autocorrección y dictado llegan como el texto que se ve en el
  teclado; Enter, Retroceso, flechas y Ctrl+Enter, como teclas.
- Con el teclado abierto, el campo enfocado queda a la vista.
- Probado en el emulador y por el usuario en su móvil.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
