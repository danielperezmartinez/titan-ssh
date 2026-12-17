---
Nombre: 'Portapapeles con imágenes y modo por sesión'
Número: 38
Estado: 'Aceptada'
Resumen: 'El portapapeles compartido de las aplicaciones remotas (ADR-0036) pasa a llevar también imágenes y se extiende al escritorio remoto, con un modo por sesión: automático (Ctrl+V en la ventana remota pega lo del cliente), manual (solo cruza lo que el usuario elige en un panel) o desactivado. Viene automático en las aplicaciones remotas y manual en el escritorio remoto. Las imágenes viajan en PNG y por trozos que pide quien las recibe, para no frenar las ventanas. Aceptada por el usuario el 2026-12-17.'
Decisión: 'Un mismo portapapeles de texto e imágenes para aplicaciones y escritorio remotos, con modo automático, manual o desactivado por sesión, y transferencia de las imágenes por trozos a petición del que pega.'
Consecuencias: 'Se pueden pegar capturas en las apps del destino. El protocolo de aplicaciones remotas pasa a la versión 6. Amplía el punto 7 de ADR-0036, que lo limitaba a texto; el resto de esa decisión sigue vigente.'
Reemplaza: []
Reemplazada por: []
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-17T18:30:00+01:00
---

# ADR-0038 · Portapapeles con imágenes y modo por sesión

Tareas: [[Imágenes en el portapapeles de las aplicaciones remotas]],
[[Panel y modo manual del portapapeles compartido]],
[[Portapapeles compartido en el escritorio remoto]] y
[[Pegar imágenes en la terminal y en el explorador SFTP]]. Amplía
[[ADR-0036 Portapapeles y pantalla propia en las aplicaciones remotas]].

## Contexto

- El uso principal es copiar una captura o un texto en un PC y pegarlo en una
  app de otro abierta como aplicación remota.
- Un espejo completo, como el de los escritorios remotos habituales, reparte
  todo lo que se copia. El aviso sin contenido de ADR-0036 lo reduce, pero
  entrar en la ventana sustituye lo que el destino tuviera copiado, y cualquier
  programa del destino puede pedir el contenido sin que el usuario pegue.
- Una captura ocupa varios megas: enviada de golpe por la misma conexión
  retrasa la imagen de las ventanas, el ratón y el teclado.

## Decisión

### Modo por sesión

1. **Automático**: como en ADR-0036. Ctrl+V en la ventana remota pega lo del
   cliente, que viaja cuando una app del destino lo pide.
2. **Manual**: cada equipo conserva su portapapeles. Solo cruza lo que el
   usuario elige en un panel, que enseña lo copiado en el cliente (miniatura o
   principio del texto) y, del destino, solo el tipo y el tamaño hasta que se
   trae.
3. **Desactivado**: no cruza nada.
4. Viene **automático en las aplicaciones remotas**, que se usan como ventanas
   locales, y **manual en el escritorio remoto**, que es un equipo aparte con
   su propio portapapeles.

### Imágenes

5. Solo PNG, hasta 32 MiB y 50 millones de píxeles. El tamaño se comprueba en
   la cabecera antes de descomprimir.
6. `APPS_CLIP_OFFER` dice qué hay (texto, imagen o ambos), porque una app del
   destino mira los formatos antes de pegar. Si hay texto e imagen, elige la
   app que pega; en el sentido contrario llega el texto.
7. Quien recibe pide la imagen por trozos, uno cada vez (`APPS_CLIP_GET` y
   `APPS_CLIP_DATA`). Así nunca hay más de un trozo por delante de la entrada o
   de las ventanas. Quien envía ajusta su tamaño, de 32 a 256 KiB, a lo que la
   red lleva en unas décimas de segundo.
8. Versión 6 del protocolo. Con un extremo anterior se comparte solo texto, con
   las mismas tramas que antes.
9. Se mantienen las reglas de ADR-0036: secretos que no salen, sin bucles,
   nada en los registros y nada guardado en el agente más allá del envío.

## Alternativas consideradas

- **Espejo en cada cambio**: lo más simple, pero reparte contraseñas y gasta
  red con imágenes que nadie pega.
- **Siempre manual**: obliga a un paso más en cada pegado también en las
  aplicaciones remotas, que se usan como locales.
- **Enviar la imagen entera de una vez**: bloquea la entrada en redes lentas.
- **Un segundo canal SSH para las imágenes**: no compite con las ventanas en el
  canal, pero sí en la conexión, y añade otro proceso del agente que coordinar.
- **Subirla por SFTP y pegar la ruta**: es lo que se hará en la terminal SSH,
  que solo admite texto; en una app gráfica no equivale a pegar.

## Consecuencias

- Positivas: capturas y texto entre equipos con el Ctrl+V de siempre, y control
  de lo que cruza en el escritorio remoto.
- Negativas / compromisos: un trozo cada vez limita la velocidad en redes con
  mucha latencia (hasta unos 2,5 MB/s con 100 ms). Copiar un *fichero* de imagen en el
  explorador no cuenta como copiar una imagen.
