---
Nombre: 'Menús que sobresalen por arriba en las aplicaciones remotas'
Estado: 'Pendiente'
Estado desde: 2026-12-16
Resumen: 'En la app de escritorio, si un menú del destino sobresale de su ventana por arriba, la imagen sale descolocada mientras está abierto. El agente supone que los menús solo sobresalen por abajo y por la derecha.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-16T11:00:00+01:00
Última modificación: 2026-12-16T11:00:00+01:00
---

# Menús que sobresalen por arriba en las aplicaciones remotas

Parte de [[Aplicaciones remotas del host como apps del cliente]].

## Qué pasa

Cuando la ventana está pegada al borde inferior de la pantalla del destino, KWin
sube sus menús y la imagen de la ventana crece hacia arriba. El agente
(`popups`, en `agent/internal/apps/serve.go`) da por hecho que la ventana empieza
en la esquina superior izquierda de la imagen. La ventana se ve desplazada hacia
abajo y el trozo que sobra se abre como si fuera un menú. Es de esperar que los
clics en ese menú tampoco acierten; sin comprobar. Por la izquierda debería pasar
lo mismo; sin comprobar.

Visto el 2026-12-16 en el banco de pruebas. En el móvil no pasa por arriba: la
ventana empieza en el borde de su propia pantalla.

## Por investigar

- Cómo saber dónde empieza la ventana dentro de la imagen: la geometría de las
  ventanas emergentes por el scripting de KWin, o comparar con la imagen
  anterior.

## Criterios de finalización

- Con la ventana en cada borde del destino, el menú sale en su sitio y se puede
  elegir una opción.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
