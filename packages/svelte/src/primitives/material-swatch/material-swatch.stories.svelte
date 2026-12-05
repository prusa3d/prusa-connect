<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import jungleGreen from './fixtures/prusament-petg-jungle-green.jpg';
  import prusaOrange from './fixtures/prusament-pla-prusa-orange.jpg';
  import MaterialSwatch from './material-swatch.svelte';

  const { Story } = defineMeta({
    title: 'Primitives/MaterialSwatch',
    component: MaterialSwatch,
  });
</script>

<!-- Beyond the React set. React ships no material-swatch.stories.tsx. -->

<Story name="A Named Colour" asChild>
  <MaterialSwatch
    class="size-10"
    material={{ name: 'PETG Slate', colorName: 'Slate', colorRgba: '#6b6f73' }}
  />
</Story>

<Story name="A Colour With No Name" asChild>
  <MaterialSwatch
    class="size-10"
    material={{ name: 'PLA', colorRgba: '#1b1b1f' }}
  />
</Story>

<Story name="No Colour" asChild>
  <MaterialSwatch class="size-10" material={{ name: 'Generic ABS' }} />
</Story>

<!-- A photo of a filament, shown while the swatch is hovered or focused. The
     photos are local copies of the OpenPrintTag catalogue's (see fixtures/),
     so the story needs no network. -->
<Story name="With A Photo" asChild>
  <MaterialSwatch
    class="size-10"
    material={{
      name: 'Prusament PLA Prusa Orange',
      colorName: 'Prusa Orange',
      colorRgba: '#ff7041ff',
    }}
    photo={prusaOrange}
  />
</Story>

<Story name="With A Photo Of A Dark Filament" asChild>
  <MaterialSwatch
    class="size-10"
    material={{
      name: 'Prusament PETG Jungle Green',
      colorName: 'Jungle Green',
      colorRgba: '#007249ff',
    }}
    photo={jungleGreen}
  />
</Story>

<!-- A photo that cannot load: the tooltip shows the material drawn as a
     spool in its colour and says there is no photo, never a broken image. -->
<Story name="With A Photo That Fails To Load" asChild>
  <MaterialSwatch
    class="size-10"
    material={{
      name: 'BioFusion Cherry Red',
      colorName: 'Cherry red',
      colorRgba: '#9b111e',
    }}
    photo="data:image/png;base64,broken"
  />
</Story>

<!-- Inside a button the swatch takes no focus of its own; the photo shows on
     hover and the button keeps the keyboard. -->
<Story name="With A Photo Inside A Button" asChild>
  <button
    type="button"
    class="inline-flex items-center gap-2 rounded-sm border border-border px-2 py-1 text-sm"
  >
    <MaterialSwatch
      class="size-4"
      focusable={false}
      material={{
        name: 'Prusament PLA Prusa Orange',
        colorName: 'Prusa Orange',
        colorRgba: '#ff7041ff',
      }}
      photo={prusaOrange}
    />
    Prusament PLA Prusa Orange
  </button>
</Story>
