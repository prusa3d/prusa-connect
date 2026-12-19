import { describe, expect, it } from 'vitest';

import { type FlashClient, FLASH_VERB, flashStoredFile } from './flash';
import {
  NO_PRINTER_STORAGE,
  NoPrinterStorage,
  PRINTER_STORAGES_UNKNOWN,
  type DeviceStorage,
} from './print';

const usb: DeviceStorage = {
  free_space: 1_000_000,
  mountpoint: '/usb',
  name: 'usb',
  read_only: false,
  type: 'USB',
};

const rom: DeviceStorage = {
  free_space: null,
  mountpoint: '/rom',
  name: 'rom',
  read_only: true,
  type: 'FLASH',
};

const request = {
  deviceId: 'printer-1',
  name: 'COREONE_6.4.0.bbf',
  source: 'firmware/COREONE_6.4.0.bbf',
  storage: 'local',
};

const fakeClient = (
  storages: readonly DeviceStorage[],
  { reported = true, ok = true, landed = 'usb/COREONE_6.4.0.bbf' } = {},
): { client: FlashClient; calls: [string, unknown][] } => {
  const calls: [string, unknown][] = [];
  const client: FlashClient = {
    listDeviceStorages: (asked) => {
      calls.push(['storages', asked]);

      return Promise.resolve({ items: [...storages], reported });
    },
    sendDeviceFile: (sent) => {
      calls.push(['send', sent]);

      return Promise.resolve({
        path: landed,
        transfer: { transfer_id: 'transfer-1' },
      } as Awaited<ReturnType<FlashClient['sendDeviceFile']>>);
    },
    sendDeviceCommand: (command) => {
      calls.push(['command', command]);

      return Promise.resolve(
        (ok
          ? { command_id: 'cmd-1', ok: true }
          : {
              command_id: 'cmd-1',
              ok: false,
              fault_code: 'core.printer/COMMAND_REFUSED',
              machine_reason: 'Printer is busy',
            }) as Awaited<ReturnType<FlashClient['sendDeviceCommand']>>,
      );
    },
  };

  return { client, calls };
};

describe('flashStoredFile', () => {
  // The printer flashes only a file at the root of its drive.
  it('sends the image to the root of the drive, then flashes it there', async () => {
    const { client, calls } = fakeClient([rom, usb]);
    const outcome = await flashStoredFile(client, request);

    expect(calls.map(([step]) => step)).toEqual([
      'storages',
      'send',
      'command',
    ]);
    expect(calls[0]?.[1]).toMatchObject({
      path: { device_id: 'printer-1' },
      query: { refresh: true },
    });
    expect(calls[1]?.[1]).toEqual({
      body: {
        path: 'usb/COREONE_6.4.0.bbf',
        source: 'firmware/COREONE_6.4.0.bbf',
        storage: 'local',
      },
      path: { device_id: 'printer-1' },
    });
    expect(calls[2]?.[1]).toMatchObject({
      body: { args: { path: 'usb/COREONE_6.4.0.bbf' }, verb: FLASH_VERB },
      path: { device_id: 'printer-1' },
    });
    expect(outcome).toEqual({
      commandId: 'cmd-1',
      faultCode: undefined,
      machineReason: undefined,
      ok: true,
      path: 'usb/COREONE_6.4.0.bbf',
      transferId: 'transfer-1',
    });
  });

  // A file the printer holds under the name is the person's to decide on,
  // and each answer reaches the route as the printer page sends it.
  it('replaces the printer’s file, or keeps both, only when asked', async () => {
    const replacing = fakeClient([usb]);
    await flashStoredFile(replacing.client, { ...request, taken: 'replace' });
    expect(replacing.calls[1]?.[1]).toEqual({
      body: {
        path: 'usb/COREONE_6.4.0.bbf',
        replace: true,
        source: 'firmware/COREONE_6.4.0.bbf',
        storage: 'local',
      },
      path: { device_id: 'printer-1' },
    });

    // The server picks the free name, and the flash goes to where it landed.
    const keeping = fakeClient([usb], {
      landed: 'usb/COREONE_6.4.0[1].bbf',
    });
    const kept = await flashStoredFile(keeping.client, {
      ...request,
      taken: 'keepBoth',
    });
    expect(keeping.calls[1]?.[1]).toEqual({
      body: {
        keep_both: true,
        path: 'usb/COREONE_6.4.0.bbf',
        source: 'firmware/COREONE_6.4.0.bbf',
        storage: 'local',
      },
      path: { device_id: 'printer-1' },
    });
    expect(keeping.calls[2]?.[1]).toMatchObject({
      body: { args: { path: 'usb/COREONE_6.4.0[1].bbf' }, verb: FLASH_VERB },
    });
    expect(kept.path).toBe('usb/COREONE_6.4.0[1].bbf');
  });

  it('flashes the printer’s own file and sends nothing', async () => {
    const { client, calls } = fakeClient([usb]);
    const outcome = await flashStoredFile(client, {
      ...request,
      taken: 'useHeld',
    });

    expect(calls.map(([step]) => step)).toEqual(['storages', 'command']);
    expect(calls[1]?.[1]).toMatchObject({
      body: { args: { path: 'usb/COREONE_6.4.0.bbf' }, verb: FLASH_VERB },
    });
    expect(outcome.transferId).toBeUndefined();
  });

  it('answers a refused flash with the printer’s words', async () => {
    const { client } = fakeClient([usb], { ok: false });
    const outcome = await flashStoredFile(client, request);

    expect(outcome.ok).toBe(false);
    expect(outcome.faultCode).toBe('core.printer/COMMAND_REFUSED');
    expect(outcome.machineReason).toBe('Printer is busy');
  });

  it('sends nothing to a printer with nowhere to write', async () => {
    const { client, calls } = fakeClient([rom]);

    const thrown = await flashStoredFile(client, request).catch(
      (error: unknown) => error,
    );
    expect(thrown).toBeInstanceOf(NoPrinterStorage);
    expect((thrown as NoPrinterStorage).code).toBe(NO_PRINTER_STORAGE);
    expect(calls.map(([step]) => step)).toEqual(['storages']);
  });

  it('sends nothing to a printer that has not reported its storages', async () => {
    const { client, calls } = fakeClient([], { reported: false });

    const thrown = await flashStoredFile(client, request).catch(
      (error: unknown) => error,
    );
    expect((thrown as NoPrinterStorage).code).toBe(PRINTER_STORAGES_UNKNOWN);
    expect(calls.map(([step]) => step)).toEqual(['storages']);
  });
});
