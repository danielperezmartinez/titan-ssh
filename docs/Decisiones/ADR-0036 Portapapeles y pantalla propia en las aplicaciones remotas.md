---
Nombre: 'Portapapeles y pantalla propia en las aplicaciones remotas'
Número: 36
Estado: 'Aceptada'
Resumen: 'Dos ampliaciones de las aplicaciones remotas (ADR-0034), con la versión 4 de su protocolo. Portapapeles de texto compartido: lo copiado en el cliente solo se anuncia al destino y viaja cuando una app lo pega; lo copiado en una app publicada llega al cliente. Nitidez en el móvil: el agente crea en KWin una pantalla invisible con el tamaño y la densidad del móvil y lleva allí la ventana mientras se usa; al dejarla vuelve a su sitio y a su tamaño. En escritorio se sigue pintando a un píxel por píxel, también con destinos con escalado. El usuario eligió la pantalla invisible y dejar el escritorio como está el 2026-12-16.'
Decisión: 'Anunciar el portapapeles del cliente y enviar su texto solo al pegar; enseñar en el móvil la ventana desde una pantalla virtual de KWin con su tamaño y densidad; y no mandar tramas nuevas a un agente que no se haya presentado con APPS_READY.'
Consecuencias: 'Texto nítido y copiar y pegar en los dos sentidos. Mientras la ventana está en el móvil no se ve en el monitor del destino, y una imagen a la densidad del móvil tiene más píxeles que enviar. Cambia el punto 4 de ADR-0035; el resto de esa decisión sigue vigente.'
Reemplaza: []
Reemplazada por: []
Fecha de creación: 2026-12-16T11:00:00+01:00
Última modificación: 2026-12-16T11:00:00+01:00
---

# ADR-0036 · Portapapeles y pantalla propia en las aplicaciones remotas

Tareas: [[Portapapeles de texto en las aplicaciones remotas]] y
[[Nitidez y escalado HiDPI en las aplicaciones remotas]]. Amplía
[[ADR-0034 Aplicaciones remotas en modo espejo]] y cambia el punto 4 de
[[ADR-0035 Aplicaciones remotas en Android como actividades]] (un píxel del
host por dp).

## Contexto

- El portapapeles puede llevar contraseñas. Enviarlo al destino en cada cambio
  las repartiría sin que nadie lo pida, y Android avisa al usuario cada vez que
  una app lee lo que copió otra.
- En el móvil, la ventana se pedía con un píxel del host por dp y se ampliaba
  unas tres veces: el texto salía borroso.
- El stream de una ventana de KWin va a la escala de la pantalla en la que está,
  y las apps se redibujan nítidas al pasar a otra con más escala. KWin deja
  crear pantallas virtuales (`stream_virtual_output` de
  `zkde_screencast_unstable_v1`), les pone la escala con
  `kde_output_management_v2` y, al cerrarlas, devuelve las ventanas a su sitio
  y a su tamaño, también si el agente muere de golpe.

## Decisión

### Protocolo

1. Versión 4. El agente contesta a `APPS_HELLO` con `APPS_READY` (versión y
   capacidades). Sin ella, el cliente no manda tramas nuevas: un agente anterior
   cierra la conexión ante un tipo que no conoce.
2. `APPS_SIZE` lleva la escala de la ventana, para que los clics, la rueda y los
   menús caigan en su sitio en destinos con escalado.

### Portapapeles

3. **Del cliente al destino**, al entrar en una ventana remota se manda solo un
   aviso (`APPS_CLIP_OFFER`). El texto viaja cuando una app del destino lo pide
   (`APPS_CLIP_GET` y `APPS_CLIP_TEXT`). Si desde el aviso se ha copiado otra
   cosa fuera de las ventanas remotas, se contesta vacío.
4. **Del destino al cliente**, llega lo que se copia con una ventana publicada
   activa en el destino, y solo se guarda si el usuario está en las ventanas
   remotas o acaba de salir de ellas (3 segundos).
5. Lo que un gestor de contraseñas del destino marca como secreto no sale de
   él. Lo que ofrece el cliente se marca igual, para que no quede en el
   historial de Klipper.
6. Un texto no vuelve a la sesión de la que vino, así que no hay bucles.
7. Solo texto, hasta 1 MiB, y nunca en los registros. Cada sesión puede
   apagarlo («Compartir el portapapeles»); viene encendido.

### Nitidez

8. **Móvil:** `APPS_SCREEN` lleva la ventana a una pantalla invisible con el
   tamaño en dp y la densidad del móvil, y la imagen se pinta píxel a píxel. Al
   girar, al salir el teclado y al volver se pide otra vez. Al dejar la pantalla
   del móvil unos 5 segundos, o al desconectar, la ventana vuelve a su sitio.
9. **Escritorio:** se sigue pintando a un píxel por píxel, sin ampliar.

## Alternativas consideradas

- **Enviar el portapapeles en cada cambio**: más sencillo, pero reparte al
  destino todo lo que se copia.
- **Teclear el texto, como la tecla Pegar de Android**: no sirve para copiar,
  dispara atajos y autocompletados, y es lento con textos largos.
- **Pedir una ventana mayor sin cambiar de escala**: nítida, pero con los
  controles diminutos.
- **Subir la escala de la pantalla real del destino**: cambia todo su
  escritorio.
- **Escalar las ventanas en el escritorio del cliente**: el usuario prefirió
  dejarlo como está.

## Consecuencias

- Positivas: texto nítido en el móvil, copiar y pegar en los dos sentidos, y la
  ventana del destino recupera su tamaño al dejar el móvil.
- Negativas / compromisos: mientras está en el móvil, la ventana no se ve en el
  monitor del destino; hay más píxeles que enviar, y no se ha medido cuánto
  pesa en una red lenta; con un agente anterior se sigue viendo como antes.
