import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { WebrtcSession } from './webrtc-session';

/** A peer connection whose state the case moves. */
class FakeConnection extends EventTarget {
  static last: FakeConnection | undefined;
  connectionState: RTCPeerConnectionState = 'new';
  readonly iceGatheringState = 'complete';
  localDescription: { sdp: string } | null = null;

  constructor() {
    super();
    FakeConnection.last = this;
  }

  readonly addTransceiver = vi.fn();
  readonly close = vi.fn();
  createOffer(): Promise<{ sdp: string }> {
    return Promise.resolve({ sdp: 'offer' });
  }
  setLocalDescription(description: { sdp: string }): Promise<void> {
    this.localDescription = description;

    return Promise.resolve();
  }
  setRemoteDescription(): Promise<void> {
    return Promise.resolve();
  }
  turn(state: RTCPeerConnectionState): void {
    this.connectionState = state;
    this.dispatchEvent(new Event('connectionstatechange'));
  }
}

/** A session that was answered, and every failure it told its picture of. */
const answered = async (watch = () => Promise.resolve('answer')) => {
  const failures: boolean[] = [];
  const session = new WebrtcSession('porch', watch);
  const viewer = {
    fail: (unreachable: boolean) => failures.push(unreachable),
    stream: () => undefined,
  };
  session.adopt(viewer);
  await vi.advanceTimersByTimeAsync(0);
  const connection = FakeConnection.last;
  if (connection === undefined) throw new Error('no connection was made');

  return { session, connection, viewer, failures };
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal('RTCPeerConnection', FakeConnection);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// ADR-20261120-mpj rules 1 and 2.
describe('WebrtcSession', () => {
  it('says the server is unreachable when the connection is not up in time', async () => {
    const { failures } = await answered();

    await vi.advanceTimersByTimeAsync(4999);
    expect(failures).toEqual([]);
    await vi.advanceTimersByTimeAsync(1);
    expect(failures).toEqual([true]);
  });

  it('says nothing of the server when the offer is refused', async () => {
    const { failures } = await answered(() =>
      Promise.reject(new Error('refused')),
    );

    expect(failures).toEqual([false]);
  });

  it('says nothing of the server when a connection that played drops', async () => {
    const { session, connection, failures } = await answered();

    connection.turn('connected');
    session.played();
    await vi.advanceTimersByTimeAsync(3_600_000);
    expect(failures).toEqual([]);
    connection.turn('failed');
    expect(failures).toEqual([false]);
  });

  it('gives up on a connected view that draws no picture', async () => {
    const { connection, failures } = await answered();

    connection.turn('connected');
    await vi.advanceTimersByTimeAsync(24_999);
    expect(failures).toEqual([]);
    await vi.advanceTimersByTimeAsync(1);
    expect(failures).toEqual([false]);
  });

  it('waits for a picture only while one is shown', async () => {
    const { session, connection, viewer, failures } = await answered();

    connection.turn('connected');
    session.release();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(session.ended).toBe(false);

    session.adopt(viewer);
    await vi.advanceTimersByTimeAsync(25_000);
    expect(failures).toEqual([false]);
  });
});
