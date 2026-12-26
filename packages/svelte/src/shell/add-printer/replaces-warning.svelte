<!--
  The server already has this machine as a printer. A person who did not ask it
  to join again is looking at a request somebody else made, so every place that
  offers to approve one shows this beside the button.
-->
<script lang="ts">
  import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';

  import { t } from '../../i18n';
  import { Alert, AlertDescription, AlertTitle } from '../../primitives';
  import type { PendingPrinter } from './types';

  let { replaces }: { replaces: NonNullable<PendingPrinter['replaces']> } =
    $props();
</script>

<Alert variant="warning" data-part="replaces">
  <TriangleAlertIcon aria-hidden="true" />
  <AlertTitle>
    {replaces.name === undefined
      ? t('addPrinter.wait.replacesUnnamed.title')
      : t('addPrinter.wait.replaces.title', { printer: replaces.name })}
  </AlertTitle>
  <AlertDescription>{t('addPrinter.wait.replaces.note')}</AlertDescription>
</Alert>
