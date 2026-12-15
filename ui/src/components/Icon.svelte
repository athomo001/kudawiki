<script lang="ts" module>
  // Trazos de los íconos del diseño aprobado (SPEC §15), 24×24 de línea. Van en el bundle:
  // sin CDN ni fuentes de íconos.
  const paths = {
    home: 'M3 11l9-7 9 7v9H3z',
    plus: 'M12 5v14M5 12h14',
    folder: 'M3 6h6l2 2h10v11H3z',
    page: 'M6 3h8l4 4v14H6z',
    edit: 'M4 20h4L19 9l-4-4L4 16z',
    history: 'M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5M12 7v5l3 2',
    code: 'M8 7l-5 5 5 5M16 7l5 5-5 5',
    people:
      'M9 4.5a3.5 3.5 0 1 1 0 7a3.5 3.5 0 0 1 0-7M2.5 20c.8-3.5 3.5-5.5 6.5-5.5s5.7 2 6.5 5.5M16 4.5a3.5 3.5 0 0 1 0 7M18.5 14.8c1.6.8 2.7 2.6 3 5.2',
    chevron: 'M6 9l6 6 6-6',
    back: 'M15 6l-6 6 6 6',
    search: 'M11 4a7 7 0 1 1 0 14a7 7 0 0 1 0-14M20 20l-3.5-3.5',
    list: 'M4 6h16M4 12h16M4 18h10',
    trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
    close: 'M6 6l12 12M18 6L6 18',
    settings: 'M4 7h10M18 7h2M4 17h4M12 17h8M14 4v6M8 14v6',
    print: 'M7 9V3h10v6M7 17H4v-7h16v7h-3M7 14h10v7H7z',
    pulse: 'M3 12h4l3-7 4 14 3-7h4',
    speaker: 'M4 9h4l5-4v14l-5-4H4zM16.5 8.5a5 5 0 0 1 0 7M19 6a8.5 8.5 0 0 1 0 12',
    pause: 'M8 5v14M16 5v14',
    stop: 'M6 6h12v12H6z',
    help: 'M12 3a9 9 0 1 1 0 18a9 9 0 0 1 0-18M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6v.6M12 17v.5',
    copy: 'M9 9h11v11H9zM5 15H4V4h11v1',
    check: 'M5 12l5 5L20 7',
    // Barra de formato del editor (diseño aprobado "Editor"): enlace, lista e imagen salen del mockup.
    link: 'M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1',
    bullets: 'M9 6h11M9 12h11M9 18h11M4 6h.5M4 12h.5M4 18h.5',
    numbers: 'M10 6h10M10 12h10M10 18h10M4 4.5h1.5v4M4 14.5h2.5L4 18h2.5',
    image: 'M4 5h16v14H4zM4 16l5-5 4 4 3-3 4 4',
    resize: 'M14 4h6v6M20 4l-7 7M10 20H4v-6M4 20l7-7',
    files: 'M9 3h6l4 4v10H9zM15 3v4h4M5 7v14h10',
    template: 'M5 3h14v18H5zM8 7h8M8 11h8M8 15h5',
    quote: 'M5 17h4v-5H6l1-5M14 17h4v-5h-3l1-5',
    keyboard: 'M3 7h18v10H3zM7 10.5h.01M11 10.5h.01M15 10.5h.01M8 14h8',
    rule: 'M4 12h16',
    lock: 'M6 11h12v9H6zM8 11V8a4 4 0 0 1 8 0v3',
    heart: 'M12 20s-7.5-4.6-7.5-10.2A4.3 4.3 0 0 1 12 7.2a4.3 4.3 0 0 1 7.5 2.6C19.5 15.4 12 20 12 20z',
    eye: 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12zM12 9a3 3 0 1 1 0 6a3 3 0 0 1 0-6',
    // Campana del diseño aprobado: notificaciones en la barra y "Seguir página" en las acciones.
    bell: 'M6 8a6 6 0 1 1 12 0c0 7 3 8 3 8H3s3-1 3-8M10 20a2 2 0 0 0 4 0',
    // Menú de administración (diseño aprobado "Kudawiki — Administración"): áreas, directorio, apariencia y correo.
    grid: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z',
    server: 'M4 4h16v6H4zM4 14h16v6H4zM8 7h.01M8 17h.01',
    palette: 'M12 3a9 9 0 0 0 0 18c1.7 0 2-1.3 1.3-2.4-.7-1.1 0-2.6 1.4-2.6H17a4 4 0 0 0 4-4c0-5-4-9-9-9M7.5 11h.01M10 7h.01M15 7h.01',
    mail: 'M3 5h18v14H3zM3.5 6l8.5 7 8.5-7',
    archive: 'M3 4h18v4H3zM5 8v12h14V8M10 12h4',
    key: 'M8 11a4 4 0 1 1 0 8a4 4 0 0 1 0-8M11 12l9-9M17 6l3 3M15 8l2 2',
    // Modo de color (§15, B4): el ícono muestra el modo actual.
    sun: 'M12 8a4 4 0 1 1 0 8a4 4 0 0 1 0-8M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4',
    moon: 'M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5',
    flower: 'M12 3.5a3 3 0 1 1 0 6a3 3 0 0 1 0-6M17.5 9a3 3 0 1 1 0 6a3 3 0 0 1 0-6M12 14.5a3 3 0 1 1 0 6a3 3 0 0 1 0-6M6.5 9a3 3 0 1 1 0 6a3 3 0 0 1 0-6',
  };
  export type IconName = keyof typeof paths | 'more';

  // El mismo ícono, armado fuera de un componente: lib/enhance.ts lo agrega al HTML de la página.
  export function iconSvg(name: keyof typeof paths): SVGSVGElement {
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('class', `icon icon-${name}`);
    svg.setAttribute('width', '18');
    svg.setAttribute('height', '18');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('aria-hidden', 'true');
    const path = document.createElementNS(ns, 'path');
    path.setAttribute('d', paths[name]);
    svg.append(path);
    return svg;
  }
</script>

<script lang="ts">
  let { name, size = 18 }: { name: IconName; size?: number } = $props();
</script>

<svg class="icon" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
  {#if name === 'more'}
    <circle cx="12" cy="5" r="1.6" /><circle cx="12" cy="12" r="1.6" /><circle cx="12" cy="19" r="1.6" />
  {:else}
    <path d={paths[name]} />
  {/if}
</svg>
