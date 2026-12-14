// Reemplaza a elkjs en el build (vite.config.ts): elkjs es EPL-2.0 sin la GPL como licencia
// secundaria, incompatible con la AGPL-3.0 de Kudawiki (SPEC §19.31, ADR-0015). Mermaid solo lo
// carga para diagramas con `layout: elk`; esos muestran este error y los demás no cambian.
export default class ELK {
  layout(): Promise<never> {
    return Promise.reject(new Error('El diseño ELK de Mermaid no está incluido en Kudawiki; usa el predeterminado.'));
  }
}
