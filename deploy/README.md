# Carpeta `deploy/`

Los archivos para correr Kudawiki. **El manual está en [INSTALAR.md](../manual/INSTALAR.md).**

| Archivo | Qué es |
| :--- | :--- |
| `compose.yaml` | El contenedor de Kudawiki, endurecido, con sus dos volúmenes (datos y llaves). |
| `.env.example` | Los valores de la instalación. Se copia a `.env` y se edita. |
| `kudawiki.service` | La unidad de systemd, para instalar sin Docker. |

Si clonaste el repositorio, los comandos `docker compose` se corren **desde esta carpeta**. Si no
clonaste, no la necesitas: cada release trae `compose.yaml` y `env.example`, y el manual dice cómo
bajarlos a una carpeta propia.
