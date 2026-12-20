<!--
  The glyph a firmware image gets where a file has no picture: a chip, drawn
  on Lucide's `cpu` outline, with FW where its core would be. It is in the
  theme's orange whatever colour the thumbnail gives a glyph, because a
  firmware image is the one file that can change the printer itself. It is
  drawn larger than the thumbnail's other glyphs, so FW stays readable, and
  never larger than the box it is drawn in.
-->
<script lang="ts">
  import type { LucideProps } from '@lucide/svelte';

  // It takes whether it is hidden from assistive technology, and a title.
  // Its size, colour and stroke are its own, so Lucide's props for those and
  // the thumbnail's glyph class are not read.
  let {
    title,
    'aria-hidden': hidden,
  }: Pick<LucideProps, 'title' | 'aria-hidden'> = $props();
</script>

<svg
  xmlns="http://www.w3.org/2000/svg"
  width="24"
  height="24"
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
  class="size-9 max-h-full max-w-full shrink-0"
  data-slot="firmware-glyph"
  aria-hidden={hidden}
>
  {#if title}<title>{title}</title>{/if}
  <g class="text-primary">
    <path
      d="M12 20v2M12 2v2M17 20v2M17 2v2M2 12h2M2 17h2M2 7h2M20 12h2M20 17h2M20 7h2M7 20v2M7 2v2"
    />
    <rect x="4" y="4" width="16" height="16" rx="2" />
    <path
      stroke="none"
      fill="currentColor"
      d="M7 9H10.6V10.3H8.4V11.5H10.2V12.8H8.4V15H7ZM11 9H12.4L12.9 12.6L13.6 10.2H14.4L15.1 12.6L15.6 9H17L16 15H14.7L14 12.6L13.3 15H12Z"
    />
  </g>
</svg>
