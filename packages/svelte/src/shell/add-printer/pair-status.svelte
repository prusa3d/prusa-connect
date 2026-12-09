<!--
  A pairing on its way: while the server and the printer exchange keys, a
  spinner; then the six digits both of them show, set large so a person can
  hold them next to the printer's screen, and what is happening now. The line
  under the code is a live region, so a screen reader hears the printer's
  answer when it comes. An exchange somebody tampered with shows no code at
  all, because the code would be one the person in the middle chose.
-->
<script lang="ts">
  import ShieldAlertIcon from '@lucide/svelte/icons/shield-alert';

  import { t } from '../../i18n';
  import {
    Alert,
    AlertDescription,
    AlertTitle,
    Button,
    Spinner,
  } from '../../primitives';
  import { formatPairingCode } from './presentation';
  import type { PrinterPairingView } from './types';

  let {
    pairing,
    onCancel,
    onAgain,
  }: {
    pairing: PrinterPairingView;
    onCancel?: (() => void) | undefined;
    onAgain?: (() => void) | undefined;
  } = $props();

  const open = $derived(
    pairing.state === 'preparing' ||
      pairing.state === 'waiting' ||
      pairing.state === 'approved',
  );

  const showsCode = $derived(
    pairing.code !== '' &&
      (pairing.state === 'waiting' || pairing.state === 'approved'),
  );

  const said = $derived.by(() => {
    switch (pairing.state) {
      case 'preparing':
        return t('addPrinter.pair.state.preparing', {
          printer: pairing.printer,
        });
      case 'waiting':
        return t('addPrinter.pair.state.waiting', { printer: pairing.printer });
      case 'approved':
        return t('addPrinter.pair.state.approved');
      case 'admitted':
        return t('addPrinter.pair.state.admitted');
      case 'refused':
        return t('addPrinter.pair.state.refused');
      case 'expired':
        return t('addPrinter.pair.state.expired');
      case 'withdrawn':
        return t('addPrinter.pair.state.withdrawn');
      case 'tampered':
        return t('addPrinter.pair.state.tampered');
      case 'failed':
        return t('addPrinter.pair.state.failed');
    }
  });
</script>

<div
  class="flex flex-col gap-4"
  data-part="pair-status"
  data-state={pairing.state}
>
  {#if showsCode}
    <div class="flex flex-col gap-1">
      <p class="text-sm text-muted-foreground">{t('addPrinter.pair.code')}</p>
      <p
        class="font-mono text-3xl font-semibold tracking-widest text-foreground"
        data-part="pair-code"
      >
        {formatPairingCode(pairing.code)}
      </p>
      {#if pairing.trustsAuthority === true}
        <p class="text-sm text-muted-foreground" data-part="pair-authority">
          {t('addPrinter.pair.authority')}
        </p>
      {/if}
    </div>
  {/if}

  {#if pairing.state === 'tampered'}
    <Alert variant="destructive" data-part="pair-tampered">
      <ShieldAlertIcon aria-hidden="true" />
      <AlertTitle>{t('addPrinter.pair.tampered.title')}</AlertTitle>
      <AlertDescription>{said}</AlertDescription>
    </Alert>
  {:else}
    <p class="flex items-center gap-2 text-sm" aria-live="polite">
      {#if open}<Spinner size="sm" />{/if}
      <span>{said}</span>
    </p>
  {/if}

  {#if (pairing.state === 'preparing' || pairing.state === 'waiting') && onCancel !== undefined}
    <div>
      <Button variant="secondary" onclick={onCancel}>
        {t('addPrinter.pair.cancel')}
      </Button>
    </div>
  {:else if !open && pairing.state !== 'admitted' && onAgain !== undefined}
    <div>
      <Button variant="secondary" onclick={onAgain}>
        {t('addPrinter.pair.again')}
      </Button>
    </div>
  {/if}
</div>
