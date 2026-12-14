import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { RememberedStorage } from '../../remembered';

const tab = (): RememberedStorage => {
  const kept = new Map<string, string>();

  return {
    getItem: (key) => kept.get(key) ?? null,
    setItem: (key, value) => {
      kept.set(key, value);
    },
    removeItem: (key) => {
      kept.delete(key);
    },
  };
};

/** The module as a page that was just loaded has it. */
const loaded = async () => {
  vi.resetModules();

  return import('./carriage');
};

beforeEach(() => {
  vi.stubGlobal('sessionStorage', tab());
  vi.stubGlobal('VideoDecoder', Object);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

// ADR-20261120-mpj rule 2.
describe('carriageFirst', () => {
  it('goes to the socket first after a reload of a tab that could not connect', async () => {
    const before = await loaded();
    expect(before.carriageFirst()).toBe('webrtc');
    before.rememberUnreachable();

    expect((await loaded()).carriageFirst()).toBe('socket');
  });

  it('keeps to WebRTC where the browser has no WebCodecs', async () => {
    const carriage = await loaded();
    carriage.rememberUnreachable();
    vi.stubGlobal('VideoDecoder', undefined);

    expect(carriage.carriageFirst()).toBe('webrtc');
  });

  it('remembers on a page where the tab storage refuses', async () => {
    vi.stubGlobal('sessionStorage', undefined);
    const carriage = await loaded();
    carriage.rememberUnreachable();

    expect(carriage.carriageFirst()).toBe('socket');
  });
});
