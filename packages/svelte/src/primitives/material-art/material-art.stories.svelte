<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import MaterialArt from './material-art.svelte';

  const { Story } = defineMeta({
    title: 'Primitives/MaterialArt',
    component: MaterialArt,
  });

  // Colours from the OpenPrintTag catalogue, as color_rgba.
  const catalogue = [
    { name: 'Prusament PLA Prusa Orange', colorRgba: '#ff7041ff' },
    { name: 'Prusament PETG Jungle Green', colorRgba: '#007249ff' },
    { name: 'Prusament ASA Light Grey', colorRgba: '#d4d1cfff' },
    { name: 'Prusament PA11 Black', colorRgba: '#181511ff' },
  ];
</script>

<!-- Beyond the React set. React ships no material-art.stories.tsx. -->

<Story name="Filament" asChild>
  <MaterialArt class="size-24" colorRgba="#ff7041ff" />
</Story>

<Story name="Filament With No Colour" asChild>
  <MaterialArt class="size-24" />
</Story>

<Story name="Resin" asChild>
  <MaterialArt class="size-24" materialClass="SLA" colorRgba="#e0a96dff" />
</Story>

<Story name="Resin With No Colour" asChild>
  <MaterialArt class="size-24" materialClass="SLA" />
</Story>

<!-- A name of its own, such as the material's, in place of Filament. -->
<Story name="With A Label" asChild>
  <MaterialArt
    class="size-24"
    colorRgba="#007249ff"
    label="Prusament PETG Jungle Green"
  />
</Story>

<!-- On a surface that stays white, such as a photo's box, the dark outlines
     stay in the dark theme too. -->
<Story name="On A Light Surface" asChild>
  <div class="rounded-sm bg-white p-4">
    <MaterialArt class="size-24" colorRgba="#ff7041ff" surface="light" />
  </div>
</Story>

<Story name="Sizes" asChild>
  <div class="flex items-end gap-4">
    <MaterialArt class="size-6" colorRgba="#ff7041ff" />
    <MaterialArt class="size-12" colorRgba="#ff7041ff" />
    <MaterialArt class="size-24" colorRgba="#ff7041ff" />
    <MaterialArt class="size-40" colorRgba="#ff7041ff" />
  </div>
</Story>

<!-- Light, dark and near-black filaments keep their outline in both themes. -->
<Story name="Catalogue Colours" asChild>
  <div class="flex flex-wrap gap-4">
    {#each catalogue as material (material.name)}
      <figure class="flex w-28 flex-col items-center gap-1 text-center text-xs">
        <MaterialArt
          class="size-20"
          colorRgba={material.colorRgba}
          label={material.name}
        />
        <figcaption>{material.name}</figcaption>
      </figure>
    {/each}
  </div>
</Story>
