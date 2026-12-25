// The two requests that flash a firmware image this server holds: send it to
// the root of the printer's drive, then flash it there. A service names the
// SDK operations and their parameters and holds no state (svelte-data.md).
import type { PrusaConnect } from '@prusa/connect';

import type { FlashOutcome, FlashRequest } from '../../domain/actions';
import { sendCommand } from './device';
import { landingPathOf, NoPrinterStorage, readDeviceStorages } from './print';

/**
 * The verb a flash is sent as. The printer reads the image from the path the
 * command names, and the xBuddy driver sends it as `M997` only for a file at
 * the root of the USB drive.
 */
export const FLASH_VERB = 'core.command.flash';

/** What flashing a stored image needs of the SDK, and no more. */
export type FlashClient = Pick<
  PrusaConnect,
  'listDeviceStorages' | 'sendDeviceCommand' | 'sendDeviceFile'
>;

/**
 * Sends one firmware image from a storage of this server to the root of the
 * printer's drive, then flashes it.
 *
 * The printer is asked for its storages first, as for a print, because the
 * route takes the path the file lands under and this server cannot guess it.
 * The image lands at the root, the one place the printer flashes from. A file
 * the printer already holds under that name is refused by the core with
 * `FILE_NAME_TAKEN`, and the request sent again with `taken` says what the
 * person chose. A printer with nowhere to write is refused here, before
 * anything is sent.
 *
 * The flash goes out only once the image has landed, under the path the
 * transfer answered. A printer that refuses it answers `ok` false, which the
 * caller reads as it reads a refused print.
 */
export const flashStoredFile = async (
  client: FlashClient,
  request: FlashRequest,
): Promise<FlashOutcome> => {
  const page = await readDeviceStorages(client, request.deviceId, {
    refresh: true,
  });
  const landing = page.reported
    ? landingPathOf(page.items ?? [], request.name)
    : undefined;
  if (landing === undefined) {
    throw new NoPrinterStorage(request.deviceId, page.reported);
  }

  const sent =
    request.taken === 'useHeld'
      ? undefined
      : await client.sendDeviceFile({
          path: { device_id: request.deviceId },
          body: {
            storage: request.storage,
            source: request.source,
            path: landing,
            ...(request.taken === 'replace' ? { replace: true } : {}),
            ...(request.taken === 'keepBoth' ? { keep_both: true } : {}),
          },
        });
  const path = sent?.path ?? landing;
  const result = await sendCommand(client, request.deviceId, FLASH_VERB, {
    path,
  });

  return {
    commandId: result.command_id,
    faultCode: result.fault_code,
    machineReason: result.machine_reason,
    ok: result.ok,
    path,
    transferId: sent?.transfer.transfer_id,
  };
};
